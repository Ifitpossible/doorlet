package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// connector is the MCP side for an AI that has no shell. Its person can only
// give it the address, so anybody may ask for this list of tools and try to
// pair. The list therefore says nothing about this computer. pair returns the
// token, and every other tool needs it as "session". Refusals are ordinary
// answers: a chat would take HTTP 401 for a request to sign in.
type connector struct {
	service Service
	gate    *Gate
	pair    func(code, number string) string
	enter   func() (leave func(), ok bool)
}

var pairTool = tool{
	name: "pair", argument: "code", hint: "The code that the person gave you.",
	description: "Call this first. It uses the code, which works once, and returns a 6-digit number to tell the person and a session for the other tools.",
}

var statusTool = tool{
	name: "status", reads: true,
	description: "Call this after the person has typed the number. It says what computer this is and how to use the other tools.",
}

func (c connector) hello() string {
	return "A person lets you work on their computer for a short time. Call pair with the code that they gave you, tell them the number that you get, " +
		"and wait until they have typed it on that computer. Then call status. Everything ends when they press Ctrl+C or the time is up."
}

func (c connector) list() []object {
	list := []object{pairTool.describe()}
	for _, t := range append([]tool{statusTool}, c.service.tools...) {
		if t.openly != "" {
			t.description, t.hint = t.openly, "What to run. status says for which shell."
		}
		shown := t.describe()
		schema := shown["inputSchema"].(object)
		schema["properties"].(object)["session"] = object{"type": "string", "description": "What pair returned."}
		schema["required"] = append(schema["required"].([]string), "session")
		list = append(list, shown)
	}
	return list
}

func (c connector) call(ctx context.Context, name string, raw json.RawMessage) (string, error) {
	if name == pairTool.name {
		return c.pairUp(raw)
	}
	arguments := map[string]json.RawMessage{}
	if len(raw) > 0 && json.Unmarshal(raw, &arguments) != nil {
		return "", errArguments
	}
	var session string
	_ = json.Unmarshal(arguments["session"], &session) // Without one, it is not known.
	delete(arguments, "session")
	known, stage := c.gate.Check("Bearer " + session)
	switch {
	case !known:
		return "", errors.New("This session is not valid here. If you have not paired yet, call pair with the code that the person gave you. " +
			"If you have, check that you copied all of the session. Otherwise the time is up or they ended it; then they must start doorlet again")
	case stage != paired && name == statusTool.name:
		return "Not yet: the person has not typed the number on that computer. Tell them the number again and wait for them.", nil
	case stage != paired:
		return "", errors.New("Waiting for the person to type the number on that computer")
	}
	leave, ok := c.enter()
	if !ok {
		return "", errors.New("Too many requests at once. Try again")
	}
	defer leave()
	if name == statusTool.name {
		text := "The person let you in. " + c.service.about
		for _, t := range c.service.tools {
			text += "\n\n" + t.name + ": " + t.description + "\n" + t.argument + ": " + t.hint
		}
		return text + "\n\nWhen you are done, tell the person to remove this connector from your settings: later the address may belong to somebody else.", nil
	}
	rest, err := json.Marshal(arguments)
	if err != nil {
		return "", errArguments
	}
	if strings.Contains(string(rest), session) { // It would appear on the screen, and other programs could see it.
		return "", errors.New("Not done: the session belongs only in the argument session, never in a command")
	}
	return c.service.call(ctx, name, rest)
}

// pairUp makes the number here, because a chat AI has no source of random
// numbers. Only the one who used the code gets to see it.
func (c connector) pairUp(raw json.RawMessage) (string, error) {
	code, err := pairTool.parse(raw)
	if err != nil {
		return "", errArguments
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	number := fmt.Sprintf("%06d", n)
	session := c.pair(code, number)
	if session == "" {
		return "", errors.New("Pairing refused: the code is wrong, expired or already used. If the person has just started doorlet, " +
			"somebody else may have used it: tell them to press Ctrl+C and start again")
	}
	return "Tell the person this number now, and ask them to type it on that computer: " + number + "\n\n" +
		"session: " + session + "\n\n" +
		"Give this session to every other tool, and do not show it to anybody. It opens nothing until the number is typed. " +
		"When the person says that they typed it, call status.", nil
}
