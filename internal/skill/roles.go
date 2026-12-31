package skill

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type role struct{ label, builtin, product string }

var roles = map[string]role{
	"screenplay": {"编剧", "novel-to-screenplay", "剧本"},
	"storyboard": {"导演", "screenplay-to-storyboard", "分镜"},
}
var skillName = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")

func validName(name string) bool {
	if len(name) > 63 || !skillName.MatchString(name) {
		return false
	}
	switch name {
	case "story-project", "story-workflow", "story-organizer", "asset-extraction", "studio-adapter",
		"demo-novel-to-screenplay", "demo-screenplay-to-storyboard":
		return false
	}
	for _, r := range roles {
		if name == r.builtin {
			return false
		}
	}
	return true
}

const policyFile = "agents/openai.yaml"

// Unclear policy values require explicit selection. Never evaluate YAML or
// import a module from an external Skill.
func restricts(text, key, allowed string) bool {
	matcher := regexp.MustCompile("(?i)(?:^|[\\s{,])[\"']?" + regexp.QuoteMeta(key) + "[\"']?\\s*:\\s*" + allowed + "(?:\\s*[,}#]|\\s*$)")
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") || !strings.Contains(line, key) {
			continue
		}
		if strings.Count(line, key) != 1 || !matcher.MatchString(line) {
			return true
		}
	}
	return false
}

// Only ordinary files below real directories may be copied or interpreted.
func localFile(root, rel string) (string, error) {
	if !filepath.IsLocal(rel) || filepath.Clean(rel) != rel {
		return "", fmt.Errorf("请指定源目录内的相对文件名 %s", rel)
	}
	path := root
	for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
		if strings.HasPrefix(part, ".") {
			return "", fmt.Errorf("不允许隐藏文件 %s", rel)
		}
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("不复制符号链接 %s", rel)
		}
		if path == filepath.Join(root, rel) && !info.Mode().IsRegular() {
			return "", fmt.Errorf("缺少普通文件 %s", rel)
		}
	}
	return path, nil
}

func explicitPolicy(dir string) (bool, error) {
	p, err := localFile(dir, filepath.FromSlash(policyFile))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	text, err := textFile(p)
	return restricts(text, "allow_implicit_invocation", "true"), err
}
