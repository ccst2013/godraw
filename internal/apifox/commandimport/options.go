package commandimport

// The actions an option maps to.
const (
	actURL           = "url"
	actMethod        = "method"
	actHead          = "head"
	actGet           = "get"
	actHeader        = "header"
	actAgent         = "agent"
	actReferer       = "referer"
	actCookie        = "cookie"
	actUser          = "user"
	actBasic         = "basic"
	actData          = "data"
	actDataRaw       = "data-raw"
	actDataBinary    = "data-binary"
	actDataURLEncode = "data-urlencode"
	actJSON          = "json"
	actForm          = "form"
	actFormString    = "form-string"
	actTimeout       = "timeout"
	actWgetPost      = "wget-post"
	actWgetBody      = "wget-body"
	actHTTPUser      = "http-user"
	actHTTPPassword  = "http-password"
	actSpider        = "spider"
	actIgnore        = "ignore"
	actLocation      = "location"
	actCompressed    = "compressed"
)

// option is one command-line option's meaning.
type option struct {
	action string
	value  bool // takes an argument
}

func flag(action string) option     { return option{action: action} }
func argument(action string) option { return option{action: action, value: true} }

// curlLong, curlShort, wgetLong and wgetShort are the options each client
// accepts, and what the workbench can express.
var curlLong = map[string]option{
	"--url":               argument(actURL),
	"--request":           argument(actMethod),
	"--head":              flag(actHead),
	"--get":               flag(actGet),
	"--header":            argument(actHeader),
	"--user-agent":        argument(actAgent),
	"--referer":           argument(actReferer),
	"--cookie":            argument(actCookie),
	"--user":              argument(actUser),
	"--basic":             flag(actBasic),
	"--data":              argument(actData),
	"--data-ascii":        argument(actData),
	"--data-raw":          argument(actDataRaw),
	"--data-binary":       argument(actDataBinary),
	"--data-urlencode":    argument(actDataURLEncode),
	"--json":              argument(actJSON),
	"--form":              argument(actForm),
	"--form-string":       argument(actFormString),
	"--max-time":          argument(actTimeout),
	"--silent":            flag(actIgnore),
	"--show-error":        flag(actIgnore),
	"--verbose":           flag(actIgnore),
	"--include":           flag(actIgnore),
	"--output":            argument(actIgnore),
	"--dump-header":       argument(actIgnore),
	"--stderr":            argument(actIgnore),
	"--write-out":         argument(actIgnore),
	"--remote-name":       flag(actIgnore),
	"--progress-bar":      flag(actIgnore),
	"--no-progress-meter": flag(actIgnore),
	"--location":          flag(actLocation),
	"--compressed":        flag(actCompressed),
}

var curlShort = map[string]option{
	"X": curlLong["--request"],
	"I": curlLong["--head"],
	"G": curlLong["--get"],
	"H": curlLong["--header"],
	"A": curlLong["--user-agent"],
	"e": curlLong["--referer"],
	"b": curlLong["--cookie"],
	"u": curlLong["--user"],
	"d": curlLong["--data"],
	"F": curlLong["--form"],
	"m": curlLong["--max-time"],
	"s": curlLong["--silent"],
	"S": curlLong["--show-error"],
	"v": curlLong["--verbose"],
	"i": curlLong["--include"],
	"o": curlLong["--output"],
	"D": curlLong["--dump-header"],
	"w": curlLong["--write-out"],
	"O": curlLong["--remote-name"],
	"#": curlLong["--progress-bar"],
	"L": curlLong["--location"],
}

var wgetLong = map[string]option{
	"--method":          argument(actMethod),
	"--spider":          flag(actSpider),
	"--header":          argument(actHeader),
	"--user-agent":      argument(actAgent),
	"--referer":         argument(actReferer),
	"--post-data":       argument(actWgetPost),
	"--body-data":       argument(actWgetBody),
	"--http-user":       argument(actHTTPUser),
	"--http-password":   argument(actHTTPPassword),
	"--timeout":         argument(actTimeout),
	"--quiet":           flag(actIgnore),
	"--server-response": flag(actIgnore),
	"--verbose":         flag(actIgnore),
	"--no-verbose":      flag(actIgnore),
	"--output-document": argument(actIgnore),
	"--output-file":     argument(actIgnore),
	"--append-output":   argument(actIgnore),
}

var wgetShort = map[string]option{
	"T": wgetLong["--timeout"],
	"q": wgetLong["--quiet"],
	"S": wgetLong["--server-response"],
	"v": wgetLong["--verbose"],
	"O": wgetLong["--output-document"],
	"o": wgetLong["--output-file"],
	"a": wgetLong["--append-output"],
}
