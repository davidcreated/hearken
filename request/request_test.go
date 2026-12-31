package request

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

type requestSpec struct {
	Items  []string `json:"items"`
	Counts []struct {
		Say      string `json:"say"`
		Quantity int    `json:"quantity"`
	} `json:"counts"`
	Counted   []string `json:"counted"`
	Uncounted []struct {
		Template string `json:"template"`
		Quantity int    `json:"quantity"`
	} `json:"uncounted"`
	Cases []struct {
		Say  string `json:"say"`
		Asks []Ask  `json:"asks"`
	} `json:"cases"`
	NotRequests []string     `json:"not_requests"`
	Departments []Department `json:"departments"`
	Plans       []struct {
		Say    string      `json:"say"`
		Expect planOutcome `json:"expect"`
	} `json:"plans"`
	Confirm []struct {
		Say    string  `json:"say"`
		Expect Confirm `json:"expect"`
	} `json:"confirm"`
}

type planOutcome struct {
	Ready      []orderOutcome `json:"ready,omitempty"`
	Covered    []string       `json:"covered,omitempty"`
	Closed     string         `json:"closed,omitempty"`
	NotOffered string         `json:"notOffered,omitempty"`
}

type orderOutcome struct {
	Department string  `json:"department"`
	Lines      [][]any `json:"lines"`
}

func readRequestSpec(t *testing.T) requestSpec {
	t.Helper()
	raw, err := os.ReadFile("../spec/requests.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec requestSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("spec/requests.json: %v", err)
	}
	if len(spec.Items) == 0 || len(spec.Counts) == 0 || len(spec.Counted) == 0 ||
		len(spec.Uncounted) == 0 || len(spec.Cases) == 0 || len(spec.NotRequests) == 0 ||
		len(spec.Departments) == 0 || len(spec.Plans) == 0 || len(spec.Confirm) == 0 {
		t.Fatal("spec/requests.json is missing a section")
	}
	return spec
}

func expectAsks(t *testing.T, say string, want []Ask) {
	t.Helper()
	got, ok := Parse(say)
	if !ok {
		t.Errorf("Parse(%q) found no request, want %v", say, want)
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse(%q) = %v, want %v", say, got, want)
	}
}

func TestCountedRequests(t *testing.T) {
	spec := readRequestSpec(t)
	for i, template := range spec.Counted {
		for j, item := range spec.Items {
			count := spec.Counts[(i+j)%len(spec.Counts)]
			say := strings.ReplaceAll(template, "{q}", count.Say+" "+item)
			expectAsks(t, say, []Ask{{Quantity: count.Quantity, Words: item}})
		}
	}
}

func TestUncountedRequests(t *testing.T) {
	spec := readRequestSpec(t)
	for _, u := range spec.Uncounted {
		for _, item := range spec.Items {
			say := strings.ReplaceAll(u.Template, "{i}", item)
			expectAsks(t, say, []Ask{{Quantity: u.Quantity, Words: item}})
		}
	}
}

func TestRequestCases(t *testing.T) {
	for _, c := range readRequestSpec(t).Cases {
		expectAsks(t, c.Say, c.Asks)
	}
}

func TestNotRequests(t *testing.T) {
	for _, say := range readRequestSpec(t).NotRequests {
		if got, ok := Parse(say); ok {
			t.Errorf("Parse(%q) = %v, want no request", say, got)
		}
	}
}

func outcomeOf(plan Plan) planOutcome {
	switch p := plan.(type) {
	case Ready:
		out := planOutcome{Covered: p.Covered()}
		for _, o := range p.Orders {
			order := orderOutcome{Department: o.Department.ID}
			for _, l := range o.Lines {
				order.Lines = append(order.Lines, []any{l.Item.ID, l.Quantity})
			}
			out.Ready = append(out.Ready, order)
		}
		return out
	case DepartmentClosed:
		return planOutcome{Closed: p.Department}
	case NotOffered:
		return planOutcome{NotOffered: p.Words}
	}
	return planOutcome{}
}

func TestPlans(t *testing.T) {
	spec := readRequestSpec(t)
	for _, c := range spec.Plans {
		asks, ok := Parse(c.Say)
		if !ok {
			t.Errorf("Parse(%q) found no request", c.Say)
			continue
		}
		got, _ := json.Marshal(outcomeOf(Match(asks, spec.Departments)))
		want, _ := json.Marshal(c.Expect)
		if string(got) != string(want) {
			t.Errorf("plan for %q = %s, want %s", c.Say, got, want)
		}
	}
}

func TestConfirm(t *testing.T) {
	for _, c := range readRequestSpec(t).Confirm {
		if got := ParseConfirm(c.Say); got != c.Expect {
			t.Errorf("ParseConfirm(%q) = %q, want %q", c.Say, got, c.Expect)
		}
	}
}
