package main

import (
	"encoding/json"
	"testing"
)

func TestPreviewKeepsRegistrationOrder(t *testing.T) {
	_, srv := newTestServer(t)
	chair := jsonHdr(map[string]string{"X-Profile": "chairman"})
	for i, c := range []string{"U1", "U2", "U3"} {
		code, body := request(t, srv, "POST", "/api/participant", map[string]any{"code": c, "order_num": i + 1}, chair)
		if code != 201 {
			t.Fatalf("participant %s: %d %s", c, code, body)
		}
	}
	request(t, srv, "POST", "/api/round", map[string]any{"code": "R1", "order_num": 1, "max_points": 10}, chair)
	for p, v := range map[string]int{"U1": 9, "U2": 10, "U3": 5} {
		code, body := request(t, srv, "POST", "/api/score", map[string]any{"participant_code": p, "round_code": "R1", "value": v}, jsonHdr(nil))
		if code != 201 {
			t.Fatalf("score %s: %d %s", p, code, body)
		}
	}

	code, body := request(t, srv, "POST", "/api/protocol/preview", nil, nil)
	if code != 200 {
		t.Fatalf("preview: %d %s", code, body)
	}

	var preview struct {
		Complete []struct {
			ParticipantCode string `json:"participant_code"`
			Total           int    `json:"total"`
			Place           int    `json:"place"`
		} `json:"complete"`
	}
	if err := json.Unmarshal([]byte(body), &preview); err != nil {
		t.Fatal(err)
	}

	want := []struct {
		code  string
		place int
	}{{"U1", 2}, {"U2", 1}, {"U3", 3}}

	if len(preview.Complete) != len(want) {
		t.Fatalf("строк %d, ожидали %d: %s", len(preview.Complete), len(want), body)
	}
	for i, w := range want {
		got := preview.Complete[i]
		if got.ParticipantCode != w.code || got.Place != w.place {
			t.Fatalf("позиция %d: получили %s место %d, ожидали %s место %d",
				i, got.ParticipantCode, got.Place, w.code, w.place)
		}
	}
}
