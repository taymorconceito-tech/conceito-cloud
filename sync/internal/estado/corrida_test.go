//go:build race

package estado

// O detector de corrida deixa o SQLite umas 20 vezes mais lento: o teste de volume encolhe.
const itensDoVolume = 5_000
