package kubernetes

import (
	"strings"
	"time"
	"unicode/utf8"
)

/*
Copyright 2024 gimlet-io

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
Original version: https://github.com/gimlet-io/capacitor/blob/12b1b8d48edbda8f0b71a7442163352064fe793c/pkg/logs/logs.go
*/

// chunks splits str into pieces of at most size bytes without cutting a UTF-8 character.
func chunks(str string, size int) []string {
	var out []string
	for len(str) > size {
		cut := size
		for cut > 0 && !utf8.RuneStart(str[cut]) {
			cut--
		}
		if cut == 0 {
			cut = size // not valid UTF-8
		}
		out = append(out, str[:cut])
		str = str[cut:]
	}
	return append(out, str)
}

// parseMessage splits a raw log line into a timestamp and the actual message.
func parseMessage(line string) (time.Time, string) {
	parts := strings.SplitN(line, " ", 2)

	if len(parts) != 2 {
		return time.Time{}, parts[0]
	}

	timestamp, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, line
	}
	return timestamp, parts[1]
}
