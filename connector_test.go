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
	host, _ := os.Hostname()
	quoted, _ := json.Marshal(folder)
	for _, secret := range []string{folder, strings.Trim(string(quoted), `"`), host, userName(), systemName(), strings.Fields(systemName())[0], shellName(), service.about} {
		if secret != "" && strings.Contains(strings.ToLower(seen), strings.ToLower(secret)) {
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
	if got := call("status", map[string]string{"session": session[1]}); !strings.Contains(got, "ABOUT") || !strings.Contains(got, "DESCRIPTION") || !strings.Contains(got, "HINT") {
		t.Error(got)
	}
	if got := call("work", map[string]string{"what": "it", "session": session[1]}); !strings.Contains(got, "did it") || len(ran) != 1 || ran[0] != "it" {
		t.Errorf("%s, ran %q", got, ran)
	}
	for _, wrong := range []string{`{"name":"work","arguments":{"session":"` + session[1] + `"}}`, `{"name":"work","arguments":{"what":"a","x":"b","session":"` + session[1] + `"}}`,
		`{"name":"work","arguments":5}`, `{"name":"pair"}`, `{"name":"nothing","arguments":{"session":"` + session[1] + `"}}`} {
		if got := ask(t, chat, "tools/call", wrong); !strings.Contains(got, `"code":-32602`) || len(ran) != 1 {
			t.Errorf("%s: %s", wrong, got)
		}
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
		<-begun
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
