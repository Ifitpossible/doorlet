package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// ask sends one MCP message without a header, as a chat's connector does.
func ask(t *testing.T, handler http.Handler, method, params string) string {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`)))
	if w.Code != 200 {
		t.Errorf("%s %s: HTTP %d; a chat would ask its person to sign in", method, params, w.Code)
	}
	return w.Body.String()
}

func arguments(t *testing.T, name string, given map[string]string) string {
	t.Helper()
	params, err := json.Marshal(object{"name": name, "arguments": given})
	if err != nil {
		t.Fatal(err)
	}
	return string(params)
}

func TestConnectorSaysNothingAboutThisComputer(t *testing.T) {
	shared, _ := testFolder(t)
	if seen := ask(t, newHandler(shared.service(func(string) {}), newGate(time.Hour, time.Now), func(string) {}), "tools/list", `{}`); strings.Contains(seen, t.Name()) || !strings.Contains(shared.root.Name(), t.Name()) || !strings.Contains(seen, "read_file") {
		t.Error(seen)
	}
	folder := t.TempDir()
	commands := newCommands(folder, func(string) {})
	defer commands.Stop()
	service := commands.service()
	chat := newHandler(service, newGate(time.Hour, time.Now), func(string) {})
	seen := ask(t, chat, "initialize", `{"protocolVersion":"2025-06-18"}`) + ask(t, chat, "tools/list", `{}`) + ask(t, chat, "ping", `{}`) +
		ask(t, chat, "tools/call", arguments(t, "status", nil)) + ask(t, chat, "tools/call", arguments(t, "run_command", map[string]string{"command": "hostname"}))
	for _, tool := range []string{"pair", "status", "run_command", "command_output", "stop_command"} {
		if !strings.Contains(seen, `"name":"`+tool+`"`) {
			t.Errorf("%s is not in the list", tool)
		}
	}
	seen = strings.NewReplacer(`\n`, " ", `\\`, `\`).Replace(seen) // As the AI reads it.
	host, _ := os.Hostname()
	for _, secret := range []string{folder, host, userName(), systemName(), strings.Fields(systemName())[0], shellName(), service.about} {
		if secret != "" && regexp.MustCompile(`(?i)(^|\W)`+regexp.QuoteMeta(secret)+`(\W|$)`).MatchString(seen) { // Not the "sh" in "shell".
			t.Errorf("a stranger learns %q", secret)
		}
	}
}

func TestConnector(t *testing.T) {
	now, ran, screen := time.Now(), []string{}, ""
	service := Service{about: "ABOUT", tools: []tool{{name: "work", argument: "what", hint: "HINT", description: "DESCRIPTION", openly: "OPENLY",
		run: func(_ context.Context, what string) (string, error) {
			ran = append(ran, what)
			return "did " + what, nil
		}}}}
	gate := newGate(time.Hour, func() time.Time { return now })
	chat := newHandler(service, gate, func(text string) { screen += text })
	call := func(name string, given map[string]string) string {
		t.Helper()
		return ask(t, chat, "tools/call", arguments(t, name, given))
	}
	refused := func(when, session, why string) {
		t.Helper()
		for _, given := range []map[string]string{{"what": "x", "session": session}, {"what": "x"}} {
			if session != "" && given["session"] == "" {
				continue
			}
			if got := call("work", given); !strings.Contains(got, `"isError":true`) || !strings.Contains(got, why) || len(ran) > 0 {
				t.Errorf("%s: %s, ran %q", when, got, ran)
			}
		}
	}
	if list := ask(t, chat, "tools/list", `{}`); !strings.Contains(list, "OPENLY") || strings.Contains(list, "DESCRIPTION") || strings.Contains(list, "HINT") ||
		!strings.Contains(list, `"required":["what","session"]`) || !strings.Contains(list, `"required":["code"]`) || !strings.Contains(list, `"required":["session"]`) {
		t.Error(list)
	}
	refused("without a session", "", "call pair")
	refused("with a wrong session", "nope", "call pair")
	if got := call("pair", map[string]string{"code": "481516"}); !strings.Contains(got, "Pairing refused") || !strings.Contains(got, `"isError":true`) {
		t.Error(got)
	}
	if !strings.Contains(screen, "wrong code was refused") || strings.Contains(screen, "481516") {
		t.Errorf("the screen shows %q", screen)
	}
	answer := call("pair", map[string]string{"code": strings.ToLower(gate.Code)})
	number, session := regexp.MustCompile(`computer: (\d{6})\\n`).FindStringSubmatch(answer), regexp.MustCompile(`session: (\w{40,})\\n`).FindStringSubmatch(answer)
	if number == nil || session == nil {
		t.Fatal(answer)
	}
	if got := call("pair", map[string]string{"code": gate.Code}); !strings.Contains(got, "Pairing refused") {
		t.Errorf("the code worked twice: %s", got)
	}
	refused("before the number", session[1], "Waiting")
	if got := call("status", map[string]string{"session": session[1]}); !strings.Contains(got, "Not yet") || strings.Contains(got, "ABOUT") {
		t.Error(got)
	}
	if gate.Approve(number[1]) != paired {
		t.Fatal("the number is not the right one")
	}
	refused("a stranger, after the pairing", "nope", "not valid")
	if got := call("status", map[string]string{"session": session[1]}); !strings.Contains(got, "ABOUT") || !strings.Contains(got, "DESCRIPTION") || !strings.Contains(got, "HINT") || !strings.Contains(got, "remove this connector") {
		t.Error(got)
	}
	if got := call("work", map[string]string{"what": "it", "session": session[1]}); !strings.Contains(got, "did it") || len(ran) != 1 || ran[0] != "it" {
		t.Errorf("%s, ran %q", got, ran)
	}
	for _, wrong := range []string{`{"name":"work","arguments":{"session":"` + session[1] + `"}}`, `{"name":"work","arguments":{"what":"a","x":"b","session":"` + session[1] + `"}}`,
		`{"name":"work","arguments":5}`, `{"name":"pair"}`, `{"name":"work","arguments":{"what":"echo ` + session[1] + `","session":"` + session[1] + `"}}`} {
		if got := ask(t, chat, "tools/call", wrong); !strings.Contains(got, `"isError":true`) || !strings.Contains(got, "Invalid arguments") && !strings.Contains(got, "Not done") || len(ran) != 1 {
			t.Errorf("%s: %s", wrong, got)
		}
	}
	if got := call("nothing", map[string]string{"session": session[1]}); !strings.Contains(got, `"code":-32602`) {
		t.Error(got)
	}
	if strings.Contains(screen, number[1]) || strings.Contains(screen, session[1]) {
		t.Errorf("the screen shows %q", screen)
	}
	now, ran = now.Add(2*time.Hour), nil
	refused("after the end", session[1], "not valid")
	if got := call("status", map[string]string{"session": session[1]}); strings.Contains(got, "ABOUT") {
		t.Errorf("after the end: %s", got)
	}
}

// Strangers must not be able to use up the places for the paired AI's calls.
func TestConnectorPlaces(t *testing.T) {
	hold, begun := make(chan struct{}), make(chan struct{}, maxRunning)
	service := Service{tools: []tool{{name: "work", optional: true, argument: "x", run: func(context.Context, string) (string, error) {
		begun <- struct{}{}
		<-hold
		return "", nil
	}}}}
	gate := newGate(time.Hour, time.Now)
	token := gate.Pair(gate.Code, "123456")
	gate.Approve("123456")
	chat := newHandler(service, gate, func(string) {})
	mine := arguments(t, "work", map[string]string{"session": token})
	done := make(chan string, maxRunning)
	for range maxRunning {
		go func() { done <- ask(t, chat, "tools/call", mine) }()
	}
	for range maxRunning {
		select {
		case <-begun:
		case text := <-done:
			t.Fatalf("not started: %s", text)
		}
	}
	if got := ask(t, chat, "tools/call", mine); !strings.Contains(got, "Too many requests") {
		t.Error(got)
	}
	if got := ask(t, chat, "tools/call", arguments(t, "work", nil)); !strings.Contains(got, "not valid") {
		t.Error(got)
	}
	close(hold)
	for range maxRunning {
		<-done
	}
	if got := ask(t, chat, "tools/call", mine); strings.Contains(got, "isError\":true") {
		t.Errorf("the places were not given back: %s", got)
	}
}

func TestConnectorNumbersDiffer(t *testing.T) {
	seen := map[string]bool{}
	for range 5 {
		gate := newGate(time.Hour, time.Now)
		answer := ask(t, newHandler(Service{}, gate, func(string) {}), "tools/call", arguments(t, "pair", map[string]string{"code": gate.Code}))
		seen[regexp.MustCompile(`\d{6}`).FindString(answer)] = true
	}
	if len(seen) < 4 { // Two may be the same once in 100000 runs.
		t.Errorf("the numbers can be guessed: %v", seen)
	}
}

func TestConnectorLimits(t *testing.T) {
	lines, gate := 0, newGate(time.Hour, time.Now)
	var left time.Duration
	service := Service{tools: []tool{{name: "work", argument: "x", optional: true, run: func(ctx context.Context, _ string) (string, error) {
		if ends, ok := ctx.Deadline(); ok {
			left = time.Until(ends)
		}
		return "", nil
	}}}}
	chat := newHandler(service, gate, func(string) { lines++ })
	for range 20 {
		ask(t, chat, "tools/call", arguments(t, "pair", map[string]string{"code": "wrong"}))
	}
	if lines != refusalsLog {
		t.Errorf("a stranger can write %d lines on the screen", lines)
	}
	token := gate.Pair(gate.Code, "123456")
	gate.Approve("123456")
	ask(t, chat, "tools/call", arguments(t, "work", map[string]string{"session": token}))
	if left <= 0 || left > callLasts {
		t.Errorf("a call may last %v", left)
	}
	for header, want := range map[string]int{"Basic " + token: 401, "Bearer nope": 401, "Bearer " + token: 200} {
		w, r := httptest.NewRecorder(), httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"id":1,"method":"tools/list"}`))
		r.Header.Set("Authorization", header)
		if chat.ServeHTTP(w, r); w.Code != want {
			t.Errorf("%.6s: HTTP %d, want %d", header, w.Code, want)
		}
	}
	w := httptest.NewRecorder()
	chat.ServeHTTP(w, httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"id":1,"method":"`+strings.Repeat("x", maxBody)+`"}`)))
	if w.Code != 413 || !strings.Contains(w.Body.String(), "too long") {
		t.Errorf("a long request: HTTP %d %s", w.Code, w.Body)
	}
}
