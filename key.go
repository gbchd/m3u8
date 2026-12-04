package m3u8

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// KeyMethod is the METHOD of a Key.
type KeyMethod string

// The key methods of the spec.
const (
	KeyMethodNone         KeyMethod = "NONE"
	KeyMethodAES128       KeyMethod = "AES-128"
	KeyMethodAES256GCM    KeyMethod = "AES-256-GCM"
	KeyMethodSampleAES    KeyMethod = "SAMPLE-AES"
	KeyMethodSampleAESCTR KeyMethod = "SAMPLE-AES-CTR"
)

var keyMethods = []KeyMethod{
	KeyMethodNone, KeyMethodAES128, KeyMethodAES256GCM, KeyMethodSampleAES, KeyMethodSampleAESCTR,
}

// isKeyFormatVersions reports whether s is a list of positive integers
// (Section 4.4.4.4).
func isKeyFormatVersions(s string) bool {
	for n := range strings.SplitSeq(s, "/") {
		if !allBytes(n, isDigit) || strings.TrimLeft(n, "0") == "" {
			return false
		}
	}
	return true
}

// Key is EXT-X-KEY in a media playlist and EXT-X-SESSION-KEY in a multivariant
// playlist.
type Key struct {
	Method            KeyMethod
	URI               string
	IV                string // hexadecimal text, starts with 0x
	KeyFormat         string
	KeyFormatVersions string
}

// parseSegmentKey reads EXT-X-KEY.
func parseSegmentKey(a *attributeReader) (Key, error) {
	k, err := parseKey(a)
	if err != nil && k.Method != "" && !slices.Contains(keyMethods, k.Method) {
		// Section 6.3.1 says to ignore this tag, but then an older key would
		// seem to apply to the segments after it.
		return Key{}, fmt.Errorf("unknown key method %q", string(k.Method))
	}
	return k, err
}

// parseSessionKey reads EXT-X-SESSION-KEY.
func parseSessionKey(a *attributeReader) (Key, error) {
	k, err := parseKey(a)
	if err != nil {
		return Key{}, err
	}
	return k, k.checkSession()
}

// parseKey also returns the method if it returns an error from finish.
func parseKey(a *attributeReader) (Key, error) {
	a.require("METHOD")
	k := Key{
		Method:            a.enum("METHOD", keyMethods...),
		URI:               a.quoted("URI"),
		KeyFormat:         a.quoted("KEYFORMAT"),
		KeyFormatVersions: a.quoted("KEYFORMATVERSIONS"),
	}
	// Section 4.2 allows only uppercase digits, but the meaning of lowercase
	// ones is clear. They are written in uppercase.
	iv, _ := a.lookup("IV", false)
	k.IV = upperHex(iv)
	if err := a.finish(); err != nil {
		return Key{Method: k.Method}, err
	}
	return k, k.check(a.vars)
}

// check applies the rules of Section 4.4.4.4 that decide if a tag is readable.
func (k Key) check(vars variables) error {
	if k.URI == "" && k.Method != KeyMethodNone {
		return errors.New("key has no URI")
	}
	if k.Method == KeyMethodNone && k != (Key{Method: KeyMethodNone}) {
		return errors.New("METHOD=NONE does not allow other attributes")
	}
	if k.IV != "" {
		if k.Method == KeyMethodAES256GCM || k.Method == KeyMethodSampleAESCTR {
			return fmt.Errorf("%s does not allow an IV", k.Method)
		}
		if err := checkHex(k.IV, vars); err != nil {
			return fmt.Errorf("IV: %w", err)
		}
		if !hasVariable(k.IV) && len(k.IV) > len("0x")+32 {
			return errors.New("IV is longer than 128 bits")
		}
	}
	// A variable can stand for any part of the list, so use a digit for it.
	versions := replaceVariables(k.KeyFormatVersions, "1")
	if versions != "" && !isKeyFormatVersions(versions) {
		return fmt.Errorf("invalid KEYFORMATVERSIONS %q", k.KeyFormatVersions)
	}
	return nil
}

// checkSession applies Section 4.4.6.5.
func (k Key) checkSession() error {
	if k.Method == KeyMethodNone {
		return errors.New("METHOD of a session key is NONE")
	}
	return nil
}

func (k *Key) minSize() int {
	return len("#EXT-X-KEY:METHOD=\n") + len(k.Method) + attributeSize("URI", k.URI) + attributeSize("IV", k.IV) +
		attributeSize("KEYFORMAT", k.KeyFormat) + attributeSize("KEYFORMATVERSIONS", k.KeyFormatVersions)
}

// key writes the tag, which is EXT-X-KEY or EXT-X-SESSION-KEY.
func (w *writer) key(tag string, k Key) {
	a := w.attributes(tag)
	a.requiredEnum("METHOD", k.Method, keyMethods...)
	w.fail(k.check(w.vars))
	a.quoted("URI", k.URI)
	if k.IV != "" {
		a.add("IV", k.IV) // k.check did the checks of hex
	}
	a.quoted("KEYFORMAT", k.KeyFormat)
	a.quoted("KEYFORMATVERSIONS", k.KeyFormatVersions)
	a.finish()
}
