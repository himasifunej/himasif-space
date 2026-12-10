package server

import (
	"testing"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
)

// Hotfix 1.0.6 (demo 1.0.5 #20): BPH's people for the header and Beban
// kerja are its members; the meeting candidates still add every kadiv.
func TestBPHSpacePeopleScope(t *testing.T) {
	o := newOrg(t)
	o.kadiv("humas", "kadiv.humas@himasif.test")
	ktok, kid := o.kadiv("bph", "ketum@himasif.test")
	var spaces api.List[api.Space]
	o.call("GET", "/api/periods/"+o.period.ID.String()+"/spaces", ktok, nil, &spaces)
	var sid id.ID
	for _, s := range spaces.Items {
		if len(s.Divisions) == 1 && s.Divisions[0].Slug == "bph" && s.Kind == api.SpaceDivision {
			sid = s.ID
		}
	}
	if sid == id.Nil {
		t.Fatal("no BPH space")
	}
	var all, own api.List[api.PersonRef]
	if c := o.call("GET", "/api/spaces/"+sid.String()+"/meeting-candidates", ktok, nil, &all); c != 200 {
		t.Fatalf("candidates = %d", c)
	}
	if c := o.call("GET", "/api/spaces/"+sid.String()+"/meeting-candidates?scope=space", ktok, nil, &own); c != 200 {
		t.Fatalf("space people = %d", c)
	}
	if len(all.Items) != 2 || len(own.Items) != 1 || own.Items[0].ID != kid {
		t.Fatalf("candidates %+v, space people %+v", all.Items, own.Items)
	}
}
