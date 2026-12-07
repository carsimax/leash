package reviewtransaction

import (
	"path"
	"regexp"
	"strings"
)

// dangerousSinkPattern is one entry of the closed catalog of insecure API
// uses. extensions is a space-separated list of lower-case file extensions
// the expression applies to.
type dangerousSinkPattern struct {
	name       string
	extensions string
	expression *regexp.Regexp
}

// sink compiles one catalog entry.
func sink(name, extensions, expression string) dangerousSinkPattern {
	return dangerousSinkPattern{name: name, extensions: extensions, expression: regexp.MustCompile(expression)}
}

const (
	rkSinkJS          = ".js .jsx .ts .tsx"
	rkSinkJVM         = ".java .kt .kts"
	rkSinkShell       = ".sh .bash .zsh"
	rkSinkComposedSh  = ".go .java .kt .kts .js .jsx .ts .tsx .py .rb .rs .cs"
	rkSinkCredentials = ".go .java .kt .kts .js .jsx .ts .tsx .py .php .rb .rs .cs"
	rkSinkWorldWrite  = ".go .js .jsx .ts .tsx .py .php .rb .rs .cs"
	rkSinkUnsafeYAML  = "unsafe YAML Python"
)

// dangerousSinkCatalog is matched in order against each added source line.
var dangerousSinkCatalog = []dangerousSinkPattern{
	sink("TLS Go", ".go", `\bInsecureSkipVerify\s*:\s*true\b`),
	sink("TLS JS", rkSinkJS, `\brejectUnauthorized\s*:\s*false\b|\bNODE_TLS_REJECT_UNAUTHORIZED\s*=\s*['"]?0\b`),
	sink("TLS Python", ".py", `\bverify\s*=\s*False\b|\bCERT_NONE\b|\bcheck_hostname\s*=\s*False\b`),
	sink("TLS Rust", ".rs", `\.danger_accept_invalid_certs\s*\(\s*true\s*\)`),
	sink("TLS Ruby", ".rb", `OpenSSL::SSL::VERIFY_NONE\b`),
	sink("TLS PHP", ".php", `\bCURLOPT_SSL_VERIFYPEER\s*=>\s*(?:false|0)\b`),
	sink("TLS C sharp", ".cs", `ServerCertificateValidationCallback\s*\+=?\s*(?:\([^)]*\)|\w+)\s*=>\s*true\b`),
	sink("TLS shell", rkSinkShell, `\bcurl\s+(?:[^;|]*\s)?(?:--insecure|-k)(?:\s|$)`),
	sink("TLS Java trust all", rkSinkJVM, `\bcheckServerTrusted\s*\([^)]*\)\s*\{\s*\}|\bHostnameVerifier\b[^;\n]*\([^)]*\)\s*->\s*true\b`),
	sink("pickle", ".py", `\bpickle\.loads?\s*\(`),
	sink(rkSinkUnsafeYAML, ".py", `\byaml\.(?:unsafe_load|load)\s*\(`),
	sink("marshal Python", ".py", `\bmarshal\.loads?\s*\(`),
	sink("Java object stream", rkSinkJVM, `\bObjectInputStream\s*\(`),
	sink("C sharp formatter", ".cs", `\bBinaryFormatter\s*\(`),
	sink("PHP unserialize", ".php", `(?:^|[^\w.])unserialize\s*\(`),
	sink("Ruby marshal", ".rb", `\bMarshal\.load\s*\(`),
	sink("Ruby YAML", ".rb", `\bYAML\.load\s*\(`),
	sink("C sharp type names", ".cs", `\bTypeNameHandling\s*(?:=|:)\s*TypeNameHandling\.(?:All|Auto)\b`),
	sink("node serialize", rkSinkJS, `\b(?:serialize|nodeSerialize)\.unserialize\s*\(`),
	sink("eval", ".js .jsx .ts .tsx .py .php .rb", `(?:^|[^\w.])eval\s*\(`),
	sink("Function constructor", rkSinkJS, `\bnew\s+Function\s*\(`),
	sink("node VM", rkSinkJS, `\bvm\.runInNewContext\s*\(`),
	sink("PHP create_function", ".php", `\bcreate_function\s*\(`),
	sink("Ruby string eval", ".rb", "\\b(?:instance_eval|class_eval)\\s*\\(\\s*[\"'`]"),
	sink("Python shell", ".py", `\bsubprocess\.(?:run|Popen|call|check_call|check_output)\s*\(\s*(?:[A-Za-z_]\w*|f["']|["'][^"']*["']\s*\+)[^;\n]*\bshell\s*=\s*True\b`),
	sink("Python system composition", ".py", `\bos\.system\s*\(\s*(?:f["']|[^)\n]*(?:\+\s*[A-Za-z_]\w*|[A-Za-z_]\w*\s*\+|%\s*[A-Za-z_]\w*|\.format\s*\(\s*[A-Za-z_]\w*))`),
	sink("PHP shell variable", ".php", "\\b(?:system|exec|shell_exec|passthru)\\s*\\(\\s*\\$\\w+|`[^`]*\\$\\w+[^`]*`"),
	sink("Ruby interpolated shell", ".rb", "`[^`]*#\\{[^}]+\\}[^`]*`|%x[({][^)}]*#\\{[^}]+\\}"),
	sink("composed sh -c", rkSinkComposedSh, "(?:[\"'](?:sh|bash)[\"']\\s*,\\s*[\"']-c[\"']\\s*,\\s*(?:\\w+|[\"'][^\"']*[\"']\\s*\\+|f[\"']|`))"),
	sink("weak credential hash", rkSinkCredentials, `(?i)\b(?:hashlib\.)?(?:md5|sha1)(?:\.Sum)?\s*\(\s*\$?\w*(?:password|passwd|secret|token)\w*\b|\bcreateHash\s*\(\s*['"](?:md5|sha1)['"]\s*\)\s*\.update\s*\(\s*\w*(?:password|passwd|secret|token)\w*\b|\bMessageDigest\.getInstance\s*\(\s*['"](?:MD5|SHA-1)['"]\s*\)\.digest\s*\(\s*\w*(?:password|passwd|secret|token)\w*\b`),
	sink("credentialed wildcard CORS", rkSinkCredentials, `(?i)Access-Control-Allow-Origin[^;\n]*\*[^;\n]*;[^\n]*Access-Control-Allow-Credentials[^\n]*true`),
	sink("world writable API", rkSinkWorldWrite, `(?i)\b(?:chmod|Chmod|mkdir|WriteFile)\s*\([^\n]*\b(?:0o777|0777|0666)\b|\bumask\s*\(\s*0\s*\)`),
	sink("world writable shell", rkSinkShell, `\bchmod\s+(?:-R\s+)?(?:777\b|o\+w\b)`),
	sink("JWT Python bypass", ".py", `\bjwt\.decode\s*\([^\n]*(?:\bverify\s*=\s*False\b|["']verify_signature["']\s*:\s*False\b|\balgorithms\s*=\s*\[\s*["']none["']\s*\])`),
	sink("JWT Go unverified", ".go", `\b(?:jwt|\w+)\.ParseUnverified\s*\(`),
	sink("JWT Java unsecured", rkSinkJVM, `\.parseUnsecuredClaims\s*\(`),
	sink("CSRF Python", ".py", `@csrf_exempt\b|\bWTF_CSRF_ENABLED\s*=\s*False\b`),
	sink("CSRF Spring", rkSinkJVM, `\.csrf\s*\(\s*\)\.disable\s*\(`),
	sink("CSRF Rails", ".rb", `\bskip_before_action\s+:verify_authenticity_token\b`),
	sink("CSRF config", ".js .jsx .ts .tsx .php .rb", `\bcsrf\s*:\s*false\b|\bcsrf\s*=>\s*false\b`),
	sink("CSRF C sharp", ".cs", `\[IgnoreAntiforgeryToken\]`),
	sink("XXE Python", ".py", `\bresolve_entities\s*=\s*True\b`),
	sink("XXE Java", rkSinkJVM, `\bXMLInputFactory\.IS_SUPPORTING_EXTERNAL_ENTITIES\s*,\s*true\b|\.setExpandEntityReferences\s*\(\s*true\s*\)`),
	sink("XXE PHP", ".php", `\bLIBXML_NOENT\b`),
	sink("XXE C sharp", ".cs", `\bDtdProcessing\.Parse\b`),
}

// yamlLoadCall finds plain yaml.load calls; safeYAMLLoaderArg recognises a
// safe loader passed in the call's arguments.
var (
	yamlLoadCall      = regexp.MustCompile(`\byaml\.load\s*\(`)
	safeYAMLLoaderArg = regexp.MustCompile(`\bLoader\s*=\s*(?:yaml\.)?C?SafeLoader\b`)
)

// dangerousSinkLine reports whether an added line of a non-test source file
// matches an entry of the catalog for the file's extension.
func dangerousSinkLine(logicalPath, line string) bool {
	if isTestRiskPath(logicalPath) || isCommentOnlySourceLine(logicalPath, line) {
		return false
	}
	extension := strings.ToLower(path.Ext(logicalPath))
	if extension == "" {
		return false
	}
	for _, entry := range dangerousSinkCatalog {
		if !rkExtensionListed(entry.extensions, extension) || !entry.expression.MatchString(line) {
			continue
		}
		if entry.name == rkSinkUnsafeYAML {
			if strings.Contains(line, "yaml.unsafe_load(") || hasUnsafeYAMLLoad(line) {
				return true
			}
			continue
		}
		return true
	}
	return false
}

// rkExtensionListed reports whether extension is one of the words of list.
func rkExtensionListed(list, extension string) bool {
	for _, candidate := range strings.Fields(list) {
		if candidate == extension {
			return true
		}
	}
	return false
}

// hasUnsafeYAMLLoad reports whether some yaml.load call on the line does not
// name a safe loader among its arguments.
func hasUnsafeYAMLLoad(line string) bool {
	for _, match := range yamlLoadCall.FindAllStringIndex(line, -1) {
		start := match[1]
		end := len(line)
		depth := 1
		for index := start; index < len(line); index++ {
			switch line[index] {
			case '(':
				depth++
			case ')':
				depth--
			}
			if depth == 0 {
				end = index
				break
			}
		}
		if !safeYAMLLoaderArg.MatchString(line[start:end]) {
			return true
		}
	}
	return false
}

// commentSyntax is the line-comment family of a source file.
type commentSyntax int

const (
	unknownComments commentSyntax = iota
	hashComments
	dashComments
	slashComments
)

var rkCommentSyntaxByExtension = map[string]commentSyntax{}

func init() {
	for _, extension := range strings.Fields(".sh .bash .zsh .py .rb .pl .pm .r .ps1 .psm1 .yaml .yml .toml .ini .conf .cfg .cmake .mk .tf .nix") {
		rkCommentSyntaxByExtension[extension] = hashComments
	}
	for _, extension := range strings.Fields(".sql .lua .hs .adb .ads") {
		rkCommentSyntaxByExtension[extension] = dashComments
	}
	for _, extension := range strings.Fields(".c .cc .cpp .h .hpp .cs .go .java .js .jsx .kt .kts .php .rs .swift .ts .tsx .scala .dart") {
		rkCommentSyntaxByExtension[extension] = slashComments
	}
}

// commentSyntaxFor picks the comment family from the file name first and
// then from its extension.
func commentSyntaxFor(logicalPath string) commentSyntax {
	base := asciiLower(path.Base(logicalPath))
	switch {
	case base == "dockerfile", base == "makefile", base == "cmakelists.txt", base == ".env",
		strings.HasPrefix(base, ".env."),
		strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt"):
		return hashComments
	}
	return rkCommentSyntaxByExtension[path.Ext(base)]
}

// isCommentOnlySourceLine reports whether a line holds nothing but a comment
// in the comment syntax of its file. Unknown syntaxes never have comments.
func isCommentOnlySourceLine(logicalPath, line string) bool {
	trimmed := strings.TrimSpace(line)
	switch commentSyntaxFor(logicalPath) {
	case hashComments:
		return strings.HasPrefix(trimmed, "#")
	case dashComments:
		return strings.HasPrefix(trimmed, "--")
	case slashComments:
		switch {
		case strings.HasPrefix(trimmed, "//"):
			return true
		case strings.HasPrefix(trimmed, "/*"):
			closing := strings.Index(trimmed[2:], "*/")
			return closing < 0 || strings.TrimSpace(trimmed[2+closing+2:]) == ""
		case strings.HasPrefix(trimmed, "*/"):
			return strings.TrimSpace(trimmed[2:]) == ""
		default:
			return trimmed == "*" || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "*\t")
		}
	}
	return false
}
