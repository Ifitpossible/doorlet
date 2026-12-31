package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	maxBody     = 64 * 1024
	maxRunning  = maxCommands + 2 // Tool calls at once.
	callLasts   = 20 * time.Second
	refusalsLog = 3 // Later ones are not printed, so nobody can flood the screen.
)

var protocols = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

type object = map[string]any

var resultLine = regexp.MustCompile(`^(.+?):\d+: `)

// A tool takes one string and returns text, which keeps both the MCP side and
// the plain side (see guide) small.
type tool struct {
	name, description, argument, hint string
	openly                            string // For those who have not paired, if the description says too much.
	optional, reads                   bool
	run                               func(context.Context, string) (string, error)
}

// toolbox is what an MCP client gets to see.
type toolbox interface {
	hello() string
	list() []object
	call(ctx context.Context, name string, arguments json.RawMessage) (string, error)
}

// Service is what a paired AI may use: either commands or one folder.
type Service struct {
	about string
	tools []tool
}

var errTool, errArguments = errors.New("Unknown tool"), errors.New("Invalid arguments. Send exactly those in the list of tools, each as a string")

func (s Service) hello() string { return s.about }

func (s Service) list() []object {
	list := []object{}
	for _, t := range s.tools {
		list = append(list, t.describe())
	}
	return list
}

func (s Service) call(ctx context.Context, name string, arguments json.RawMessage) (string, error) {
	wanted, ok := s.find(name)
	if !ok {
		return "", errTool
	}
	argument, err := wanted.parse(arguments)
	if err != nil {
		return "", errArguments
	}
	return wanted.run(ctx, argument)
}

func (s Service) find(name string) (tool, bool) {
	i := slices.IndexFunc(s.tools, func(t tool) bool { return t.name == name })
	if i < 0 {
		return tool{}, false
	}
	return s.tools[i], true
}

func (t tool) describe() object {
	required, properties := []string{}, object{}
	if t.argument != "" {
		properties[t.argument] = object{"type": "string", "description": t.hint}
		if !t.optional {
			required = append(required, t.argument)
		}
	}
	return object{
		"name": t.name, "description": t.description, "annotations": object{"readOnlyHint": t.reads},
		"inputSchema": object{
			"type": "object", "required": required, "additionalProperties": false, "properties": properties,
		},
	}
}

func (t tool) parse(raw json.RawMessage) (string, error) {
	arguments := map[string]*string{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &arguments); err != nil {
			return "", err
		}
	}
	value := arguments[t.argument]
	delete(arguments, t.argument)
	if len(arguments) > 0 || value == nil && !t.optional {
		return "", errors.New("wrong arguments")
	}
	if value == nil {
		return "", nil
	}
	return *value, nil
}

type rpcRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		ProtocolVersion string          `json:"protocolVersion"`
		Name            string          `json:"name"`
		Arguments       json.RawMessage `json:"arguments"`
	} `json:"params"`
}

// answer handles one MCP message; nil means it was a notification.
func answer(ctx context.Context, box toolbox, request rpcRequest) object {
	if request.ID == nil {
		return nil
	}
	reply := object{"jsonrpc": "2.0", "id": request.ID}
	fail := func(code int, message string) object {
		reply["error"] = object{"code": code, "message": message}
		return reply
	}
	switch request.Method {
	case "initialize":
		version := request.Params.ProtocolVersion
		if !slices.Contains(protocols, version) {
			version = protocols[0]
		}
		reply["result"] = object{
			"protocolVersion": version, "capabilities": object{"tools": object{}},
			"serverInfo":   object{"name": "doorlet", "version": appVersion},
			"instructions": box.hello(),
		}
	case "ping":
		reply["result"] = object{}
	case "tools/list":
		reply["result"] = object{"tools": box.list()}
	case "tools/call":
		text, err := box.call(ctx, request.Params.Name, request.Params.Arguments)
		if err == errTool {
			return fail(-32602, err.Error())
		}
		if err != nil {
			text = err.Error()
		}
		reply["result"] = object{"content": []object{{"type": "text", "text": text}}, "isError": err != nil}
	default:
		return fail(-32601, "Method not found")
	}
	return reply
}

// brief quotes a text, so that it cannot send control codes to the terminal.
func brief(text string) string {
	if runes := []rune(text); len(runes) > 200 { // The end of a path matters most.
		return strconv.QuoteToASCII(string(runes[:60])) + "..." + strconv.QuoteToASCII(string(runes[len(runes)-140:]))
	}
	return strconv.QuoteToGraphic(text)
}

// sources names the files that search results came from.
func sources(results string) string {
	var names []string
	for _, line := range strings.Split(results, "\n") {
		if match := resultLine.FindStringSubmatch(line); match != nil && !slices.Contains(names, match[1]) {
			names = append(names, match[1])
		}
	}
	first := []string{}
	for _, name := range names[:min(len(names), 5)] {
		first = append(first, brief(name))
	}
	text := strconv.Itoa(len(names)) + " file(s): " + strings.Join(first, ", ")
	if len(names) > len(first) {
		text += ", ..."
	}
	return text
}

func newHandler(service Service, gate *Gate, log func(string)) http.Handler {
	send := func(w http.ResponseWriter, status int, body any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if body != nil {
			_ = json.NewEncoder(w).Encode(body)
		}
	}
	say := func(w http.ResponseWriter, status int, text string) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(text))
	}
	running := make(chan struct{}, maxRunning)
	enter := func() (leave func(), ok bool) {
		select {
		case running <- struct{}{}:
			return func() { <-running }, true
		default:
			return nil, false
		}
	}
	during := func(r *http.Request) (context.Context, context.CancelFunc) {
		return context.WithTimeout(r.Context(), answerWithin("https://"+r.Host))
	}
	// inside lets only the paired AI in, and only so many requests at once.
	inside := func(next func(http.ResponseWriter, *http.Request, context.Context)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			known, stage := gate.Check(r.Header.Get("Authorization"))
			if !known {
				send(w, http.StatusUnauthorized, object{"error": "This token is not valid here. Perhaps the session has ended"})
				return
			}
			if stage != paired {
				send(w, http.StatusForbidden, object{"error": "Waiting for the number to be typed on the computer"})
				return
			}
			leave, ok := enter()
			if !ok {
				send(w, http.StatusTooManyRequests, object{"error": "Too many requests at once. Try again"})
				return
			}
			defer leave()
			ctx, cancel := during(r)
			defer cancel()
			next(w, r, ctx)
		}
	}
	var refusals atomic.Int32
	pair := func(code, number string) string {
		token := gate.Pair(code, number)
		if token == "" && gate.Stage() == waitingForCode && refusals.Add(1) <= refusalsLog {
			log("A pairing attempt with a wrong code was refused.")
		}
		return token
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /pair", func(w http.ResponseWriter, r *http.Request) {
		code, number := pairRequest(r.Body)
		if code == "" || !isNumber(number) { // The code is not used up by this.
			say(w, http.StatusBadRequest, "Nothing was paired, and this did not use up the code. Send code=CODE&number=NUMBER (6 digits), or JSON: {\"code\":\"CODE\",\"number\":\"NUMBER\"}\n")
			return
		}
		token := pair(code, number)
		if token == "" {
			send(w, http.StatusForbidden, object{"error": "Pairing refused"})
			return
		}
		if r.Header.Get("Accept") == "text/plain" { // A file for curl -H @file, as in the guide.
			say(w, http.StatusOK, "Authorization: Bearer "+token+"\n"+skipWarnings())
			return
		}
		send(w, http.StatusOK, object{"token": token})
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { say(w, http.StatusOK, guide(r.Host)) })
	mcp := func(box toolbox) func(http.ResponseWriter, *http.Request, context.Context) {
		return func(w http.ResponseWriter, r *http.Request, ctx context.Context) {
			var request rpcRequest
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				if _, long := errors.AsType[*http.MaxBytesError](err); long {
					send(w, http.StatusRequestEntityTooLarge, object{"error": "The request is too long. Send less than 64 KB at once"})
					return
				}
				send(w, http.StatusBadRequest, nil)
				return
			}
			if reply := answer(ctx, box, request); reply != nil {
				send(w, http.StatusOK, reply)
			} else {
				send(w, http.StatusAccepted, nil)
			}
		}
	}
	withToken, withoutToken := inside(mcp(service)), mcp(connector{service, gate, pair, enter})
	mux.HandleFunc("POST /mcp", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			withToken(w, r)
			return
		}
		ctx, cancel := during(r)
		defer cancel()
		withoutToken(w, r, ctx)
	})
	mux.HandleFunc("GET /tools", inside(func(w http.ResponseWriter, _ *http.Request, _ context.Context) {
		text := service.about + "\n\n"
		for _, t := range service.tools {
			text += "/tool/" + t.name + "\n  " + t.description + "\n  Body: " + t.hint + "\n"
		}
		say(w, http.StatusOK, text)
	}))
	mux.HandleFunc("POST /tool/{name}", inside(func(w http.ResponseWriter, r *http.Request, ctx context.Context) {
		wanted, ok := service.find(r.PathValue("name"))
		if !ok {
			say(w, http.StatusNotFound, "Unknown tool. GET /tools lists them.\n")
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			say(w, http.StatusRequestEntityTooLarge, "The body is too long.\n")
			return
		}
		// A "here document", as in the guide, always ends with a line break.
		text, err := wanted.run(ctx, strings.TrimRight(string(body), "\r\n"))
		if err != nil {
			say(w, http.StatusBadRequest, err.Error()+"\n")
			return
		}
		say(w, http.StatusOK, text+"\n")
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		// Browsers send Origin; no web page has any business here.
		if r.Header.Get("Origin") != "" {
			send(w, http.StatusForbidden, nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		mux.ServeHTTP(w, r)
	})
}

// pairRequest reads a form, as in the guide, or JSON. In JSON some AIs lose a
// quote or a bracket between those of the shell, so the guide has none.
func pairRequest(from io.Reader) (code, number string) {
	data, err := io.ReadAll(from)
	if err != nil {
		return "", ""
	}
	text := strings.TrimSpace(string(data))
	if strings.HasPrefix(text, "{") {
		var body struct{ Code, Number string }
		if json.NewDecoder(strings.NewReader(text)).Decode(&body) != nil {
			return "", ""
		}
		return body.Code, body.Number
	}
	form, err := url.ParseQuery(text)
	if err != nil {
		return "", ""
	}
	return form.Get("code"), form.Get("number")
}

var plainHost = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]+)?$`)

// What our own guide starts with.
const guideStart = "doorlet: a person lets you, an AI, work on their computer"

// guide tells an AI that has a shell how to pair and work with curl alone. It
// is public, so it says nothing about this computer.
func guide(host string) string {
	if !plainHost.MatchString(host) {
		host = "HOST"
	}
	base := "https://" + host
	if strings.HasPrefix(host, "127.0.0.1") {
		base = "http://" + host
	}
	warning := skipWarning(base)
	if warning != "" {
		warning = " -H '" + warning + "'"
	}
	return strings.ReplaceAll(guideStart+` for a short time.
You need the CODE that the person gave you. It works once.

Several computers in one chat? Each has its own URL and CODE. Use a file name
of its own for each, such as doorlet-2.auth in the place of doorlet.auth: the
second would overwrite the first. Say which number is for which computer.

1. Pair. This makes a random 6-digit number (do not think one up) and saves
   your token in a file, so that it is never shown:

   umask 077
   N=$(od -An -N4 -tu4 /dev/urandom | awk 'NF{printf "%06d", $1 % 1000000}')
   curl -sSf BASE/pair -H 'Accept: text/plain'`+warning+` -o doorlet.auth -d "code=CODE&number=$N" &&
     grep -q '^Authorization: ' doorlet.auth && echo "number: $N"

   Put the person's code in the place of CODE. No "number:" line means that
   you are not paired. Stay in this folder, or the file is not found later.

   Error 400 means that the code or the 6 digits did not arrive. That did not
   use up the code: copy the commands again, each on a line of its own.
   Error 403 means that the code is wrong, expired or already used. If the
   person has just started doorlet, somebody else may have used the code:
   tell them to press Ctrl+C and start again.

2. Tell the person the number, and wait until they say that they typed it on
   that computer. Before that the token opens nothing, and you get "Waiting".
   It works until they end the session or its time is up; then start again
   with a new URL and CODE. If only the address stops working, ask them for
   the new one on their screen, and go on with the same token.

3. See what you can do, then do it. The body is the tool's only argument:

   curl -sS -m 40 BASE/tools -H @doorlet.auth
   curl -sS -m 40 BASE/tool/NAME -H @doorlet.auth --data-binary @- <<'EOF'
   ARGUMENT
   EOF

   A command that takes longer than a few seconds goes on: you get its output
   so far and an id to ask for the rest. Each answer has only what is new, so
   put the parts together yourself. The last line tells the state of the
   command: [exit code N], [stopped] or [still running; ... id N]. If the
   last answer got lost, ask for it again with command_output and the id. If
   a request got no answer at all, the command may still have run. Before you
   repeat it, call command_output with an empty body: it lists what is running
   and names the last id. Ask for that id: the answer shows the command.

4. Delete doorlet.auth (and any others) when you are done.

No shell? If you can use an MCP connector, the person can add BASE/mcp
(Streamable HTTP, no sign-in). Then call its tool "pair" with the code. A
client that sends the token of step 1 in a header needs no pair.
Everything ends when the person presses Ctrl+C or the time is up.
`, "BASE", base)
}

func newServer(handler http.Handler) *http.Server {
	server := &http.Server{
		Handler: handler, ReadTimeout: 15 * time.Second,
		WriteTimeout: callLasts + 40*time.Second, MaxHeaderBytes: 16 * 1024,
	}
	// An AI may pause for minutes between two requests. If its proxy then used
	// a connection again that has ended here meanwhile, the request would fail.
	server.SetKeepAlivesEnabled(false)
	return server
}
