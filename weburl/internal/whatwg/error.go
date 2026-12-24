/*
 * Copyright 2020 National Library of Norway.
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

import "errors"

// The parser stops at these validation errors. Errors it can go on after are
// not reported.
var (
	errDomainToASCII                        = errors.New("unicode ToASCII records an error or returns the empty string")
	errDomainPercentEncoded                 = errors.New("the input's host to be processed as a domain contains a percent-encoded byte")
	errHostInvalidCodePoint                 = errors.New("an opaque host (in a URL that is not special) contains a forbidden host code point")
	errIPv4EmptyPart                        = errors.New("an IPv4 address ends with a U+002E (.)")
	errIPv4TooFewParts                      = errors.New("an IPv4 address has fewer than four parts")
	errIPv4TooManyParts                     = errors.New("an IPv4 address has more than four parts")
	errIPv4NonNumericPart                   = errors.New("an IPv4 address contains a non-numeric part")
	errIPv4NonDecimalPart                   = errors.New("the IPv4 address contains numbers expressed using hexadecimal or octal digits")
	errIPv4OutOfRangePart                   = errors.New("an IPv4 address contains a part that is greater than 255")
	errIPv4NonASCIIInput                    = errors.New("an IPv4 address is derived from a non-ASCII string through IDNA processing")
	errIPv6Unclosed                         = errors.New("an IPv6 address is missing the closing U+005D (])")
	errIPv6InvalidCompression               = errors.New("an IPv6 address begins with improper compression")
	errIPv6TooManyPieces                    = errors.New("an IPv6 address has more than eight pieces")
	errIPv6MultipleCompression              = errors.New("an IPv6 address contains multiple instances of '::'")
	errIPv6InvalidCodePoint                 = errors.New("an IPv6 address contains a code point that is neither an ASCII hex digit nor a U+003A (:). Or it unexpectedly ends")
	errIPv6TooFewPieces                     = errors.New("an uncompressed IPv6 address contains fewer than 8 pieces")
	errIPv6PieceLeadingZero                 = errors.New("an IPv6 address piece contains a leading U+0030 (0)")
	errIPv4InIPv6TooManyPieces              = errors.New("an IPv4 address is found in an IPv6 address, but the IPv6 address has more than 6 pieces")
	errIPv4InIPv6InvalidCodePoint           = errors.New("an IPv4 address is found in an IPv6 address and one of the following is true: 1. An IPv4 part is empty or contains a non-ASCII digit. 2. An IPv4 part contains a leading 0. 3. There are too many IPv4 parts")
	errIPv4InIPv6OutOfRangePart             = errors.New("an IPv4 address is found in an IPv6 address and one of the IPv4 parts is greater than 255")
	errIPv4InIPv6TooFewParts                = errors.New("an IPv4 address is found in an IPv6 address and there are too few IPv4 parts")
	errInvalidURLUnit                       = errors.New("a code point is found that is not a URL unit")
	errSpecialSchemeMissingFollowingSolidus = errors.New("the input’s scheme is not followed by '//'")
	errMissingSchemeNonRelativeURL          = errors.New("the input is missing a scheme, because it does not begin with an ASCII alpha, and either no base URL was provided or the base URL cannot be used as a base URL because it has an opaque path")
	errInvalidReverseSolidus                = errors.New("the URL has a special scheme and it uses U+005C (\\) instead of U+002F (/)")
	errInvalidCredentials                   = errors.New("the input includes credentials")
	errHostMissing                          = errors.New("the input has a special scheme, but does not contain a host")
	errPortOutOfRange                       = errors.New("the input's port is outside the range [0-65535]")
	errPortInvalid                          = errors.New("the input's port is not a number")
	errFileInvalidWindowsDriveLetter        = errors.New("the input is a relative-URL string that starts with a Windows drive letter and the base URL’s scheme is 'file'")
	errFileInvalidWindowsDriveLetterHost    = errors.New("a file: URL’s host is a Windows drive letter")
)
