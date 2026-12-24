/*
 * Copyright 2019 National Library of Norway.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *       http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// Changed from the original: see README.md.

package whatwg

import (
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

// idnaProfile configures Unicode ToASCII as the domain parser needs it, with
// beStrict false.
// https://url.spec.whatwg.org/#concept-domain-to-ascii
var idnaProfile = idna.New(
	idna.MapForLookup(),
	idna.VerifyDNSLength(false),
	idna.StrictDomainName(false),
	idna.CheckHyphens(false),
	idna.CheckJoiners(true),
	idna.BidiRule(),
	idna.Transitional(false),
)

// domainParser implements the domain parser algorithm.
// https://url.spec.whatwg.org/#concept-domain-parser
func domainParser(domain string) (string, error) {
	// If domain is an ASCII string, then set result to domain, lowercased.
	// Otherwise, set result to domain parser ToASCII with domain and false. If
	// result is failure, then return failure.
	var result string
	if isASCII(domain) {
		result = strings.ToLower(domain)
	} else {
		var err error
		if result, err = idnaProfile.ToASCII(domain); err != nil {
			return "", err
		}
	}

	// If result is the empty string, then return failure.
	if result == "" {
		return "", errDomainToASCII
	}

	// If result contains a forbidden domain code point, then return failure.
	for _, r := range result {
		if r < utf8.RuneSelf && forbiddenDomainASCII[r] {
			return "", errors.New("the host contains a forbidden domain code point")
		}
	}
	return result, nil
}

// parsedHost is a serialized host. Parsing does not change the URL until the
// host has been accepted.
type parsedHost struct {
	value string
}

func (u *URL) setParsedHost(host parsedHost) {
	u.host = host.value
	u.hasHost = true
}

// parseHost implements the host parser.
// https://url.spec.whatwg.org/#concept-host-parser
func parseHost(input []byte, isOpaque bool) (parsedHost, error) {
	// If input starts with U+005B ([), then:
	if len(input) > 0 && input[0] == '[' {
		// If input does not end with U+005D (]),
		if input[len(input)-1] != ']' {
			return parsedHost{}, errIPv6Unclosed
		}
		// Return the result of IPv6 parsing input with its leading U+005B ([)
		// and trailing U+005D (]) removed.
		addr, err := parseIPv6(input[1 : len(input)-1])
		if err != nil {
			return parsedHost{}, err
		}
		return parsedHost{value: addr.StringWithBrackets()}, nil
	}

	// If isOpaque is true, then return the result of opaque-host parsing input.
	if isOpaque {
		host, err := parseOpaqueHost(input)
		return parsedHost{value: host}, err
	}

	// Assert: input is not the empty string.
	if len(input) == 0 {
		return parsedHost{}, nil
	}

	// Implementation note: percent-decoding mutates its buffer. Copy only when
	// there is something to decode, so the input is never modified.
	buf := input
	if hasPctXX(buf) {
		buf = percentDecodeInPlace(append([]byte(nil), buf...))
	}

	// Let domain be the result of running UTF-8 decode without BOM on the
	// percent-decoding of input.
	if len(buf) >= 3 &&
		buf[0] == 0xEF &&
		buf[1] == 0xBB &&
		buf[2] == 0xBF {
		buf = buf[3:]
	}

	// Implementation note: x/net/idna treats malformed UTF-8 as U+FFFD, so it
	// reaches the failure required by the standard without a utf8.Valid scan.

	// Let asciiDomain be the result of running the domain parser with domain and
	// false.
	asciiDomain, err := domainParser(string(buf))
	// If asciiDomain is failure, then return failure.
	if err != nil {
		return parsedHost{}, err
	}
	// If asciiDomain ends in a number, return the result of IPv4 parsing it.
	if endsInANumber(asciiDomain) {
		addr, err := parseIPv4(asciiDomain)
		if err != nil {
			return parsedHost{}, err
		}
		return parsedHost{value: addr.String()}, nil
	}

	// Return asciiDomain.
	return parsedHost{value: asciiDomain}, nil
}

// parseOpaqueHost implements the opaque-host parser.
// https://url.spec.whatwg.org/#concept-opaque-host-parser
func parseOpaqueHost(input []byte) (string, error) {
	out := make([]byte, 0, len(input))
	for _, r := range string(input) {
		// If input contains a forbidden host code point, then return failure.
		if r < utf8.RuneSelf && forbiddenHostASCII[r] {
			return "", errHostInvalidCodePoint
		}
		// Return the result of running UTF-8 percent-encode on input using the
		// C0 control percent-encode set.
		out = appendPercentEncoded(out, r, C0PercentEncodeSet)
	}
	return string(out), nil
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
