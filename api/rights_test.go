package main

import (
	"testing"
)

func TestProfileRights(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	setScore(t, srv, "U1", 8)
	setScore(t, srv, "U2", 5)
	setScore(t, srv, "U3", 1)
	publish(t, srv)

	code, body := request(t, srv, "POST", "/api/appeal/1/review", map[string]any{
		"action": "pass", "expected_version": 1,
	}, jsonHdr(map[string]string{"X-Profile": "participant"}))
	if code != 403 {
		t.Fatalf("участник не должен передавать апелляцию в C: %d %s", code, body)
	}

	id := createAppeal(t, srv, "U1", 9, nil)
	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/review", map[string]any{
		"action": "pass", "expected_version": 1,
	}, jsonHdr(map[string]string{"X-Profile": "secretary"}))
	if code != 200 {
		t.Fatalf("секретарь должен передавать в C: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{
		"decision": "accepted", "expected_version": 1,
	}, jsonHdr(map[string]string{"X-Profile": "secretary"}))
	if code != 403 {
		t.Fatalf("секретарь не должен решать за жюри: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{
		"decision": "accepted", "expected_version": 1,
	}, jsonHdr(map[string]string{"X-Profile": "member"}))
	if code != 200 {
		t.Fatalf("член жюри должен решать: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/confirm", map[string]any{
		"expected_version": 1,
	}, jsonHdr(map[string]string{"X-Profile": "member"}))
	if code != 403 {
		t.Fatalf("член жюри не должен подтверждать итог: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/confirm", map[string]any{
		"expected_version": 1,
	}, jsonHdr(map[string]string{"X-Profile": "secretary"}))
	if code != 200 {
		t.Fatalf("секретарь должен подтверждать итог: %d %s", code, body)
	}
}
