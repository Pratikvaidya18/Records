// Package golden is the behaviour-preservation safety net for the planned
// modularisation (detangle plan D0). It holds tests only: they render every
// catalogue register on fixed synthetic fixtures, run the validation engine on
// a fixed dataset, and compare digests with the committed baselines in
// testdata/. See README.md.
package golden
