package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"math/big"
	"strings"
	"sync"
	"time"
)

// No 0/O, 1/I/L or U: the code is meant to be read off a photo.
const alphabet = "23456789ABCDEFGHJKMNPQRSTVWXYZ"

const (
	codeLength    = 28 // About 137 bits, so there is no need to count wrong guesses.
	codeLasts     = 5 * time.Minute
	approvalLasts = 5 * time.Minute
	numberTries   = 3
)

type stage int

const (
	waitingForCode stage = iota
	waitingForNumber
	paired
	ended
)

// Gate decides who may read. The single-use code proves that somebody saw this
// screen. The number proves which client that is: only the one that used the
// code knows it, and tells its person, who types it here. This screen must never
// show it, nor any other text that a client chose: a stranger who used a
// photographed code first could otherwise display their own number and be
// approved by mistake.
type Gate struct {
	Code  string
	Asked chan struct{} // Receives once, when the code is used.

	mu           sync.Mutex
	now          func() time.Time
	sessionLasts time.Duration
	stage        stage
	ends         time.Time // When the current stage runs out.
	codeHash     [32]byte
	tokenHash    [32]byte
	number       string
	tries        int
}

func newGate(sessionLasts time.Duration, now func() time.Time) *Gate {
	raw := make([]byte, codeLength)
	for i := range raw {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic(err)
		}
		raw[i] = alphabet[n.Int64()]
	}
	var groups []string
	for i := 0; i < codeLength; i += 4 {
		groups = append(groups, string(raw[i:i+4]))
	}
	return &Gate{
		Code: strings.Join(groups, "-"), Asked: make(chan struct{}, 1),
		now: now, sessionLasts: sessionLasts, ends: now().Add(codeLasts),
		codeHash: sha256.Sum256(raw), tries: numberTries,
	}
}

func normalize(code string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' {
			return r
		}
		return -1
	}, strings.ToUpper(code))
}

func isNumber(text string) bool {
	return len(text) == 6 && strings.Trim(text, "0123456789") == ""
}

func same(value string, hash [32]byte) bool {
	got := sha256.Sum256([]byte(value))
	return subtle.ConstantTimeCompare(got[:], hash[:]) == 1
}

// current applies the time limits. The caller holds the lock.
func (g *Gate) current() stage {
	now := g.now()
	// Go's own clock may stop while a laptop sleeps, so check the wall clock too.
	if !now.Before(g.ends) || !now.Round(0).Before(g.ends.Round(0)) {
		g.stage = ended
	}
	return g.stage
}

func (g *Gate) Stage() stage {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.current()
}

// Pair takes the code once and returns a token that opens nothing until the
// number is typed on this computer. It returns "" when refused.
func (g *Gate) Pair(code, number string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.current() != waitingForCode || !isNumber(number) || !same(normalize(code), g.codeHash) {
		return ""
	}
	token := rand.Text() + rand.Text()
	g.tokenHash, g.number = sha256.Sum256([]byte(token)), number
	g.stage, g.ends = waitingForNumber, g.now().Add(approvalLasts)
	g.Asked <- struct{}{}
	return token
}

// Approve takes the number typed on this computer.
func (g *Gate) Approve(typed string) stage {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.current() != waitingForNumber {
		return g.stage
	}
	if normalize(typed) == g.number {
		g.stage, g.ends = paired, g.now().Add(g.sessionLasts)
	} else if g.tries--; g.tries == 0 {
		g.stage = ended
	}
	return g.stage
}

// Check reports whether the header carries the right token, and the stage.
func (g *Gate) Check(header string) (bool, stage) {
	token, ok := strings.CutPrefix(header, "Bearer ")
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.current()
	return ok && (now == waitingForNumber || now == paired) && same(token, g.tokenHash), now
}
