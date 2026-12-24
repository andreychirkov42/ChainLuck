package config

import "testing"

func TestWorkerSettings(t *testing.T) {
	t.Setenv("POOL_SIZE", "")
	t.Setenv("REVEAL_GAS_LIMIT", "")
	cfg, err := LoadWorker()
	if err != nil || cfg.PoolSize != 10 || cfg.GasLimit != 300000 {
		t.Fatalf("cfg=%v err=%v", cfg, err)
	}
	for _, name := range []string{"POOL_SIZE", "REVEAL_GAS_LIMIT"} {
		for _, value := range []string{"0", "-1", "private-value", "1000000000000000000000", " 2", "+2", "02"} {
			t.Setenv(name, value)
			if _, err := LoadWorker(); err == nil {
				t.Fatalf("accepted %s=%s", name, value)
			}
		}
		t.Setenv(name, "")
	}
	t.Setenv("POOL_SIZE", "101")
	if _, err := LoadWorker(); err == nil {
		t.Fatal("accepted oversized pool")
	}
	t.Setenv("POOL_SIZE", "100")
	t.Setenv("REVEAL_GAS_LIMIT", "3000000")
	if _, err := LoadWorker(); err != nil {
		t.Fatal(err)
	}
}
