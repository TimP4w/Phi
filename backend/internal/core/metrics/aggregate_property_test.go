package metrics_test

import (
	"math"
	"sort"
	"testing"

	"github.com/timp4w/phi/internal/core/metrics"
	"pgregory.net/rapid"
)

func podKey() *rapid.Generator[metrics.PodKey] {
	return rapid.Custom(func(t *rapid.T) metrics.PodKey {
		return metrics.PodKey{
			Namespace: rapid.SampledFrom([]string{"ns1", "ns2", "ns3"}).Draw(t, "ns"),
			Name:      rapid.StringMatching(`[a-z]{1,6}`).Draw(t, "name"),
		}
	})
}

func finiteFloat() *rapid.Generator[float64] {
	return rapid.Float64Range(-1e9, 1e9)
}

func sampleGen() *rapid.Generator[metrics.Sample] {
	return rapid.Custom(func(t *rapid.T) metrics.Sample {
		return metrics.Sample{
			Timestamp: rapid.Int64Range(0, 50).Draw(t, "ts"),
			Value:     finiteFloat().Draw(t, "v"),
		}
	})
}

func byPodGen() *rapid.Generator[map[metrics.PodKey]metrics.Series] {
	return rapid.Custom(func(t *rapid.T) map[metrics.PodKey]metrics.Series {
		m := map[metrics.PodKey]metrics.Series{}
		n := rapid.IntRange(0, 5).Draw(t, "pods")
		for i := 0; i < n; i++ {
			k := podKey().Draw(t, "k")
			m[k] = rapid.SliceOfN(sampleGen(), 0, 6).Draw(t, "series")
		}
		return m
	})
}

func TestSumSeries_SortedByTimestamp(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		byPod := byPodGen().Draw(t, "byPod")
		keys := rapid.SliceOf(podKey()).Draw(t, "keys")

		out := metrics.SumSeries(byPod, keys)
		if !sort.SliceIsSorted(out, func(i, j int) bool { return out[i].Timestamp < out[j].Timestamp }) {
			t.Fatalf("output not sorted by timestamp: %+v", out)
		}
		// Strictly increasing: each timestamp appears at most once.
		for i := 1; i < len(out); i++ {
			if out[i].Timestamp == out[i-1].Timestamp {
				t.Fatalf("duplicate timestamp %d in output", out[i].Timestamp)
			}
		}
	})
}

func TestSumSeries_OrderIndependentTotals(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		byPod := byPodGen().Draw(t, "byPod")
		keys := rapid.SliceOf(podKey()).Draw(t, "keys")
		shuffled := rapid.Permutation(append([]metrics.PodKey(nil), keys...)).Draw(t, "perm")

		a := totalsByTimestamp(metrics.SumSeries(byPod, keys))
		b := totalsByTimestamp(metrics.SumSeries(byPod, shuffled))
		for ts, va := range a {
			if math.Abs(va-b[ts]) > 1e-6 {
				t.Fatalf("key order changed total at t=%d: %v vs %v", ts, va, b[ts])
			}
		}
		if len(a) != len(b) {
			t.Fatalf("key order changed timestamp set: %d vs %d", len(a), len(b))
		}
	})
}

func TestSumSeries_PreservesGrandTotal(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		byPod := byPodGen().Draw(t, "byPod")
		keys := rapid.SliceOf(podKey()).Draw(t, "keys")

		var want float64
		for _, k := range keys {
			for _, s := range byPod[k] {
				want += s.Value
			}
		}
		var got float64
		for _, s := range metrics.SumSeries(byPod, keys) {
			got += s.Value
		}
		if math.Abs(want-got) > 1e-6 {
			t.Fatalf("grand total not preserved: want %v, got %v", want, got)
		}
	})
}

func totalsByTimestamp(s metrics.Series) map[int64]float64 {
	m := map[int64]float64{}
	for _, sample := range s {
		m[sample.Timestamp] += sample.Value
	}
	return m
}

// fullCoverageInputs builds an AggregateSpec input set where every pod fully
// covers both requests and limits, so both totals must be reported.
func fullCoverageInputs(t *rapid.T) (keys []metrics.PodKey, req, lim, reqCount, containers, limCount map[metrics.PodKey]float64) {
	keys = rapid.SliceOfNDistinct(podKey(), 1, 5, func(k metrics.PodKey) metrics.PodKey { return k }).Draw(t, "keys")
	req = map[metrics.PodKey]float64{}
	lim = map[metrics.PodKey]float64{}
	reqCount = map[metrics.PodKey]float64{}
	containers = map[metrics.PodKey]float64{}
	limCount = map[metrics.PodKey]float64{}
	for _, k := range keys {
		c := float64(rapid.IntRange(1, 4).Draw(t, "containers"))
		containers[k] = c
		reqCount[k] = c
		limCount[k] = c
		req[k] = rapid.Float64Range(0, 1e6).Draw(t, "req")
		lim[k] = rapid.Float64Range(0, 1e6).Draw(t, "lim")
	}
	return
}

func TestAggregateSpec_FullCoverageSumsExactly(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		keys, req, lim, reqCount, containers, limCount := fullCoverageInputs(t)

		sv := metrics.AggregateSpec(keys, req, lim, reqCount, containers, limCount)
		if sv.Requests == nil || sv.Limits == nil {
			t.Fatal("full coverage must report both requests and limits")
		}
		var wantReq, wantLim float64
		for _, k := range keys {
			wantReq += req[k]
			wantLim += lim[k]
		}
		if math.Abs(*sv.Requests-wantReq) > 1e-3 || math.Abs(*sv.Limits-wantLim) > 1e-3 {
			t.Fatalf("sums wrong: req %v want %v, lim %v want %v", *sv.Requests, wantReq, *sv.Limits, wantLim)
		}
	})
}

func TestAggregateSpec_UncoveredContainerSuppressesRequests(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		keys, req, lim, reqCount, containers, limCount := fullCoverageInputs(t)
		// Knock one pod's request count below its container count: requests can no
		// longer be trusted, but limits remain fully covered.
		victim := keys[rapid.IntRange(0, len(keys)-1).Draw(t, "victim")]
		reqCount[victim] = containers[victim] - 1

		sv := metrics.AggregateSpec(keys, req, lim, reqCount, containers, limCount)
		if sv.Requests != nil {
			t.Fatalf("requests should be nil when a container is uncovered, got %v", *sv.Requests)
		}
		if sv.Limits == nil {
			t.Fatal("limits should still be reported when only requests are uncovered")
		}
	})
}

func TestAggregateSpec_EmptyKeysNeverReports(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		sv := metrics.AggregateSpec(nil,
			map[metrics.PodKey]float64{}, map[metrics.PodKey]float64{},
			map[metrics.PodKey]float64{}, map[metrics.PodKey]float64{},
			map[metrics.PodKey]float64{})
		if sv.Requests != nil || sv.Limits != nil {
			t.Fatal("empty key set must report neither requests nor limits")
		}
	})
}
