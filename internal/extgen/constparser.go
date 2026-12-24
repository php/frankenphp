package extgen

import (
	"bufio"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var constRegex = regexp.MustCompile(`//\s*export_php:const$`)
var classConstRegex = regexp.MustCompile(`//\s*export_php:classconst\s+(\w+)$`)

// The optional group before "=" is the explicit Go type of a typed constant
// declaration such as "const Perm os.FileMode = 0o755".
var constDeclRegex = regexp.MustCompile(`const\s+(\w+)(?:\s+[\w.\[\]*]+)?\s*=\s*(.+)`)
var constBlockDeclRegex = regexp.MustCompile(`^(\w+)(?:\s+[\w.\[\]*]+)?\s*=\s*(.+)$`)
var constNameRegex = regexp.MustCompile(`^(\w+)$`)

type ConstantParser struct{}

func (cp *ConstantParser) parse(filename string) (constants []phpConstant, err error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}

	defer func() {
		err = errors.Join(err, file.Close())
	}()

	blockIotas := constBlockIotas(filename)
	scanner := bufio.NewScanner(file)

	lineNumber := 0
	expectConstDecl := false
	expectClassConstDecl := false
	currentClassName := ""
	currentConstantValue := 0
	inConstBlock := false
	exportAllInBlock := false
	lastConstValue := ""
	lastConstWasIota := false

	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())

		if constRegex.MatchString(line) {
			expectConstDecl = true
			expectClassConstDecl = false
			currentClassName = ""

			continue
		}

		if matches := classConstRegex.FindStringSubmatch(line); len(matches) == 2 {
			expectClassConstDecl = true
			expectConstDecl = false
			currentClassName = matches[1]

			continue
		}

		line = stripLineComment(line)

		if strings.HasPrefix(line, "const (") {
			inConstBlock = true
			currentConstantValue = 0
			if expectConstDecl || expectClassConstDecl {
				exportAllInBlock = true
			}
			continue
		}

		if inConstBlock && line == ")" {
			inConstBlock = false
			exportAllInBlock = false
			expectConstDecl = false
			expectClassConstDecl = false
			currentClassName = ""
			lastConstValue = ""
			lastConstWasIota = false
			continue
		}

		if (expectConstDecl || expectClassConstDecl) && strings.HasPrefix(line, "const ") && !inConstBlock {
			matches := constDeclRegex.FindStringSubmatch(line)
			if len(matches) == 3 {
				name := matches[1]
				value := normalizeConstValue(strings.TrimSpace(matches[2]))

				constant := phpConstant{
					Name:       name,
					Value:      value,
					IsIota:     value == "iota",
					lineNumber: lineNumber,
					ClassName:  currentClassName,
				}

				constant.PhpType = determineConstantType(value)

				if constant.IsIota {
					constant.Value = fmt.Sprintf("%d", currentConstantValue)
					constant.PhpType = phpInt
					currentConstantValue++
					lastConstWasIota = true
					lastConstValue = constant.Value
				}

				constants = append(constants, constant)
			} else {
				return nil, fmt.Errorf("invalid constant declaration at line %d: %s", lineNumber, line)
			}
			expectConstDecl = false
			expectClassConstDecl = false
		} else if inConstBlock {
			iotaValue, ok := blockIotas[lineNumber]
			if !ok {
				continue
			}

			name := ""
			value := lastConstValue
			isIota := lastConstWasIota

			if matches := constBlockDeclRegex.FindStringSubmatch(line); len(matches) == 3 {
				name = matches[1]
				value = normalizeConstValue(strings.TrimSpace(matches[2]))
				isIota = value == "iota"
			} else if matches := constNameRegex.FindStringSubmatch(line); len(matches) == 2 {
				name = matches[1]
			} else {
				continue
			}

			lastConstValue = value
			lastConstWasIota = isIota

			if !expectConstDecl && !expectClassConstDecl && !exportAllInBlock {
				continue
			}

			constant := phpConstant{
				Name:       name,
				Value:      value,
				IsIota:     isIota,
				lineNumber: lineNumber,
				ClassName:  currentClassName,
				PhpType:    determineConstantType(value),
			}

			if isIota {
				constant.Value = fmt.Sprintf("%d", iotaValue)
				constant.PhpType = phpInt
			}

			constants = append(constants, constant)
			expectConstDecl = false
			expectClassConstDecl = false
		} else if (expectConstDecl || expectClassConstDecl) && !strings.HasPrefix(line, "//") && line != "" && !inConstBlock {
			// we expected a const declaration but found something else, reset
			expectConstDecl = false
			expectClassConstDecl = false
			currentClassName = ""
		}
	}

	return constants, scanner.Err()
}

// constBlockIotas maps the line of each constant declared in a const block to
// the value of iota on that line. Syntax errors are ignored here because
// SourceAnalyzer reports them.
func constBlockIotas(filename string) map[int]int {
	iotas := make(map[int]int)
	fset := token.NewFileSet()

	node, _ := parser.ParseFile(fset, filename, nil, parser.SkipObjectResolution)
	if node == nil {
		return iotas
	}

	for _, decl := range node.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl.Tok != token.CONST || !genDecl.Lparen.IsValid() {
			continue
		}

		for i, spec := range genDecl.Specs {
			// ignore //line directives, the caller counts physical lines
			iotas[fset.PositionFor(spec.Pos(), false).Line] = i
		}
	}

	return iotas
}

func stripLineComment(line string) string {
	file := token.NewFileSet().AddFile("", -1, len(line))

	var s scanner.Scanner
	s.Init(file, []byte(line), nil, scanner.ScanComments)

	for {
		pos, tok, _ := s.Scan()
		switch tok {
		case token.EOF:
			return line
		case token.COMMENT:
			return strings.TrimSpace(line[:file.Offset(pos)])
		}
	}
}

// normalizeConstValue rewrites Go literals that neither C nor PHP understand.
// Only raw string literals qualify: they are re-quoted as regular double-quoted
// strings, which both languages accept.
func normalizeConstValue(value string) string {
	if !strings.HasPrefix(value, "`") || !strings.HasSuffix(value, "`") || len(value) < 2 {
		return value
	}

	unquoted, err := strconv.Unquote(value)
	if err != nil {
		return value
	}

	return strconv.Quote(unquoted)
}

// determineConstantType analyzes the value and determines its type
func determineConstantType(value string) phpType {
	value = strings.TrimSpace(value)

	if (strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`)) ||
		(strings.HasPrefix(value, "`") && strings.HasSuffix(value, "`")) {
		return phpString
	}

	if value == "true" || value == "false" {
		return phpBool
	}

	// check for integer literals, including hex, octal, binary
	if _, err := strconv.ParseInt(value, 0, 64); err == nil {
		return phpInt
	}

	if _, err := strconv.ParseFloat(value, 64); err == nil {
		return phpFloat
	}

	return phpInt
}
