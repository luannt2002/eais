package quota

type ConsumeDecision struct {
	Allowed        bool
	Used           int64
	Quota          int64
	OverageCharged int64
	RemainingWall  int64
}

type QuotaConfig struct {
	MonthlyQuota    int64
	OveragePrice    int64
	DailyTokenLimit int64
}
