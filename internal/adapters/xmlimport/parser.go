package xmlimport

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"io"
	"strings"
	"time"
)

const MaxFileBytes = 8 << 20
const MaxPatients = 10000

type node struct {
	name, text string
	children   []node
}
type parser struct {
	ctx     context.Context
	decoder *xml.Decoder
	limited *io.LimitedReader
}

func (p *parser) next() (xml.Token, error) {
	if e := p.ctx.Err(); e != nil {
		return nil, e
	}
	t, e := p.decoder.Token()
	if p.limited.N <= 0 {
		return nil, errors.New("XML превышает 8 MiB.")
	}
	if e != nil && e != io.EOF {
		line, col := p.decoder.InputPos()
		return nil, fmt.Errorf("Некорректный XML или неподдерживаемая кодировка: строка %d, столбец %d.", line, col)
	}
	if _, ok := t.(xml.Directive); ok {
		return nil, errors.New("DTD и пользовательские entities запрещены.")
	}
	return t, e
}
func (p *parser) read(start xml.StartElement, depth int) (node, error) {
	n := node{name: start.Name.Local}
	if depth > 5 || start.Name.Space != "" || len(start.Attr) > 0 {
		return n, errors.New("Недопустимая структура или namespace XML.")
	}
	for {
		t, e := p.next()
		if e != nil {
			return n, e
		}
		switch v := t.(type) {
		case xml.StartElement:
			if len(n.children) >= 101 {
				return n, errors.New("Слишком много элементов XML.")
			}
			c, e := p.read(v, depth+1)
			if e != nil {
				return n, e
			}
			n.children = append(n.children, c)
		case xml.CharData:
			n.text += string(v)
			if len(n.text) > 8192 {
				return n, errors.New("Значение XML превышает лимит.")
			}
		case xml.EndElement:
			return n, nil
		case xml.ProcInst:
			return n, errors.New("Инструкции внутри XML запрещены.")
		}
	}
}
func leaves(n node, allowed ...string) (map[string]string, error) {
	m := map[string]string{}
	for _, c := range n.children {
		found := false
		for _, name := range allowed {
			if c.name == name {
				found = true
			}
		}
		if !found || len(c.children) > 0 {
			return nil, errors.New("Неизвестное поле или структура XML.")
		}
		if _, exists := m[c.name]; exists {
			return nil, errors.New("Поле XML повторяется.")
		}
		m[c.name] = strings.TrimSpace(c.text)
	}
	return m, nil
}
func convert(n node, zone string) (domain.Patient, error) {
	var p domain.Patient
	var fields node
	var diagnoses *node
	for _, c := range n.children {
		if c.name == "diagnoses" {
			if diagnoses != nil {
				return p, errors.New("Поле diagnoses повторяется.")
			}
			copy := c
			diagnoses = &copy
		} else {
			fields.children = append(fields.children, c)
		}
	}
	m, e := leaves(fields, "id", "firstName", "lastName", "patronymicName", "sex", "birthDate")
	if e != nil {
		return p, e
	}
	if len(m) != 6 || diagnoses == nil {
		return p, errors.New("В Patient отсутствуют обязательные поля.")
	}
	p = domain.Patient{ExternalPatientID: m["id"], FirstName: m["firstName"], LastName: m["lastName"], MiddleName: m["patronymicName"], BirthDate: m["birthDate"]}
	switch m["sex"] {
	case "М":
		p.Sex = domain.SexMale
	case "Ж":
		p.Sex = domain.SexFemale
	default:
		return p, errors.New("Поле sex должно содержать М или Ж.")
	}
	if strings.TrimSpace(diagnoses.text) != "" {
		return p, errors.New("Некорректное поле diagnoses.")
	}
	for _, d := range diagnoses.children {
		if d.name != "diagnosis" {
			return p, errors.New("Ожидается diagnosis.")
		}
		v, e := leaves(d, "diagnosed_at", "icdCode", "icdTitle")
		if e != nil || len(v) != 3 {
			return p, errors.New("Некорректные поля diagnosis.")
		}
		at, e := LocalTime(v["diagnosed_at"], zone)
		if e != nil {
			return p, e
		}
		p.Diagnoses = append(p.Diagnoses, domain.Diagnosis{Code: v["icdCode"], Title: v["icdTitle"], DiagnosedAt: at})
	}
	return p, domain.ValidatePatient(p)
}
func Parse(ctx context.Context, input io.Reader, zone string) ([]domain.Patient, error) {
	if _, e := time.LoadLocation(zone); e != nil {
		return nil, errors.New("Неизвестный SourceTimeZone.")
	}
	limited := &io.LimitedReader{R: input, N: MaxFileBytes + 1}
	p := parser{ctx: ctx, decoder: xml.NewDecoder(limited), limited: limited}
	var result []domain.Patient
	seen := map[string]bool{}
	started, closed := false, false
	for {
		t, e := p.next()
		if e == io.EOF {
			if !closed {
				return nil, errors.New("XML не содержит полного Patients.")
			}
			return result, nil
		}
		if e != nil {
			return nil, e
		}
		switch v := t.(type) {
		case xml.StartElement:
			if !started {
				if v.Name.Local != "Patients" || v.Name.Space != "" || len(v.Attr) > 0 {
					return nil, errors.New("Ожидается Patients без namespace.")
				}
				started = true
				continue
			}
			if closed || v.Name.Local != "Patient" {
				return nil, errors.New("Ожидается Patient внутри Patients.")
			}
			if len(result) >= MaxPatients {
				return nil, errors.New("Превышен лимит 10000 пациентов.")
			}
			n, e := p.read(v, 1)
			if e != nil {
				return nil, e
			}
			patient, e := convert(n, zone)
			if e != nil {
				return nil, fmt.Errorf("Запись %d: %s", len(result)+1, e.Error())
			}
			if seen[patient.ExternalPatientID] {
				return nil, fmt.Errorf("Запись %d: повтор внешнего id в файле.", len(result)+1)
			}
			seen[patient.ExternalPatientID] = true
			result = append(result, patient)
		case xml.EndElement:
			closed = true
		case xml.CharData:
			if strings.TrimSpace(string(v)) != "" {
				return nil, errors.New("Неожиданный текст в XML.")
			}
		case xml.ProcInst:
			if started || v.Target != "xml" {
				return nil, errors.New("Недопустимая инструкция XML.")
			}
		}
	}
}
func LocalTime(value, zone string) (time.Time, error) {
	const layout = "2006-01-02T15:04:05"
	wall, e := time.Parse(layout, value)
	if e != nil || wall.Format(layout) != value {
		return time.Time{}, errors.New("Некорректное поле diagnosed_at; ожидается дата со временем и секундами.")
	}
	loc, e := time.LoadLocation(zone)
	if e != nil {
		return time.Time{}, errors.New("Неизвестный SourceTimeZone.")
	}
	offsets := map[int]bool{}
	for h := -48; h <= 48; h += 3 {
		_, offset := wall.Add(time.Duration(h) * time.Hour).In(loc).Zone()
		offsets[offset] = true
	}
	var matches []time.Time
	for offset := range offsets {
		candidate := wall.Add(-time.Duration(offset) * time.Second).In(loc)
		if candidate.Format(layout) == value {
			matches = append(matches, candidate)
		}
	}
	if len(matches) != 1 {
		return time.Time{}, errors.New("diagnosed_at неоднозначно или не существует в SourceTimeZone.")
	}
	if err := domain.ValidateClinicalTimeOffset(matches[0]); err != nil {
		return time.Time{}, err
	}
	return matches[0], nil
}
