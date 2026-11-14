package processcommand

import (
	"fmt"
	"strings"
)

// cmd.exe has different quoting from CommandLineToArgvW. The percent guard
// follows Rust std's batch argument encoding: %cd:~,% expands to an empty
// substring, preventing adjacent percent signs from forming variable references.
// See https://github.com/rust-lang/rust/blob/main/library/std/src/sys/args/windows.rs
// and https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/cmd.
func batchCommandLine(executable string, args []string) (string, error) {
	if strings.ContainsAny(executable, "\x00\r\n\"^%") || strings.HasSuffix(executable, `\`) {
		return "", fmt.Errorf("batch executable %q contains syntax cmd.exe cannot safely represent", executable)
	}

	var line strings.Builder
	line.WriteString(`cmd.exe /d /e:on /v:off /s /c ""`)
	line.WriteString(executable)
	line.WriteByte('"')

	for index, arg := range args {
		if strings.ContainsAny(arg, "\x00\r\n") {
			return "", fmt.Errorf("batch argument %d contains NUL or a line break that cmd.exe cannot preserve", index+1)
		}

		line.WriteString(` "`)
		backslashes := 0

		for _, character := range arg {
			if character == '\\' {
				backslashes++
			} else {
				if character == '"' {
					line.WriteString(strings.Repeat(`\`, backslashes))
					line.WriteByte('"')
				} else if character == '%' {
					line.WriteString(`%%cd:~,`)
				}

				backslashes = 0
			}

			line.WriteRune(character)
		}

		line.WriteString(strings.Repeat(`\`, backslashes))
		line.WriteByte('"')
	}

	line.WriteByte('"')
	return line.String(), nil
}
