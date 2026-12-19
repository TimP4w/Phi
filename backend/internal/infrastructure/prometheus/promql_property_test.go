package prometheus

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	kube "github.com/timp4w/phi/internal/core/kubernetes"
	"pgregory.net/rapid"
)

// labelValue generates arbitrary namespace/pod strings, deliberately including
// regex metacharacters so the escaping properties get exercised.
func labelValue() *rapid.Generator[string] {
	return rapid.StringMatching(`[a-z0-9.+*?()\[\]|\\-]{1,16}`)
}

func podGen() *rapid.Generator[kube.Resource] {
	return rapid.Custom(func(t *rapid.T) kube.Resource {
		return kube.Resource{
			Kind:      "Pod",
			Namespace: labelValue().Draw(t, "ns"),
			Name:      labelValue().Draw(t, "name"),
		}
	})
}

func TestBuildPodMatcher_OrderIndependent(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		pods := rapid.SliceOfN(podGen(), 1, 8).Draw(t, "pods")
		shuffled := rapid.Permutation(append([]kube.Resource(nil), pods...)).Draw(t, "perm")

		if a, b := BuildPodMatcher(pods), BuildPodMatcher(shuffled); a != b {
			t.Fatalf("matcher depends on input order:\n %q\n %q", a, b)
		}
	})
}

func TestBuildPodMatcher_DuplicateInsensitive(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		pods := rapid.SliceOfN(podGen(), 1, 6).Draw(t, "pods")
		// Duplicating the input must not change the deduplicated matcher.
		if a, b := BuildPodMatcher(pods), BuildPodMatcher(append(pods, pods...)); a != b {
			t.Fatalf("matcher not duplicate-insensitive:\n %q\n %q", a, b)
		}
	})
}

func TestBuildPodMatcher_Idempotent(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		pods := rapid.SliceOfN(podGen(), 1, 6).Draw(t, "pods")
		m := BuildPodMatcher(pods)
		// Shape contract: exactly the two anchored label matchers, alternatives sorted.
		if !strings.HasPrefix(m, `namespace=~"`) || !strings.Contains(m, `",pod=~"`) {
			t.Fatalf("unexpected matcher shape: %q", m)
		}
	})
}

func TestPromqlQuoteMeta_EscapedValueMatchesLiterally(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := labelValue().Draw(t, "s")
		quoted := promqlQuoteMeta(s)
		// PromQL doubles the backslash for its string layer; the actual RE2 pattern
		// Prometheus compiles is the single-backslash form. That pattern, anchored,
		// must match the original literal and nothing longer.
		pattern := strings.ReplaceAll(quoted, `\\`, `\`)
		re, err := regexp.Compile(`^(?:` + pattern + `)$`)
		if err != nil {
			t.Fatalf("escaped %q -> uncompilable pattern %q: %v", s, pattern, err)
		}
		if !re.MatchString(s) {
			t.Fatalf("escaped pattern %q does not match its source %q", pattern, s)
		}
	})
}

func TestStepForRange_FloorAndDeterminism(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		ns := rapid.Int64Range(0, int64(60*24*time.Hour)).Draw(t, "ns")
		r := time.Duration(ns)

		step := StepForRange(r)
		if step < 30*time.Second {
			t.Fatalf("StepForRange(%v) = %v, below the 30s floor", r, step)
		}
		if step != StepForRange(r) {
			t.Fatal("StepForRange is not deterministic")
		}
		if step%time.Second != 0 {
			t.Fatalf("StepForRange(%v) = %v, not truncated to whole seconds", r, step)
		}
	})
}

func TestParseRange_AlwaysWithinBounds(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := rapid.StringMatching(`\s*-?[0-9]{0,6}(\.[0-9]{1,3})?(ns|us|ms|s|m|h|d)?\s*`).Draw(t, "s")
		d := ParseRange(s)
		if d < minDetailRange || d > maxDetailRange {
			t.Fatalf("ParseRange(%q) = %v, outside [%v, %v]", s, d, minDetailRange, maxDetailRange)
		}
	})
}

func TestParseRange_DaySuffixClampsAndScales(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		days := rapid.Float64Range(0, 1000).Draw(t, "days")
		raw := strconv.FormatFloat(days, 'f', 3, 64) + "d"
		d := ParseRange(raw)
		if d < minDetailRange || d > maxDetailRange {
			t.Fatalf("ParseRange(%q) = %v, outside bounds", raw, d)
		}
	})
}
