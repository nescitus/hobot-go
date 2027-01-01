package params

const UseEarlySearchStop = true

var (
    AmafWeight          = 0.80
    ExplorationConstant = 0.0125
    ResignThreshold     = 0.20
    MinResignVisits     = 200
	RaveEquivalent   = 2500.0
	ExpandVisits     = 8
	SearchReport     = 500
)

// Hobot priors
var (
	PriorEven        = 10.0
	PriorCapture     = 15.0
	PriorCaptureMany = 30.0
	PriorSnapback    = 30.0
	PriorConnectAndDie = 80.0
	PriorUnescapableAtari = 40.0
	PriorDefensiveConnection = 100.0
	PriorVulnerableSingleStone = 10.0
	PriorSelfAtari   = 10.0
	PriorLadder      = 50.0 // replaces ordinary self-atari penalty on ladder thresats
	PriorBadSingleSelfAtari = 25.0
	PriorSelfAtariMakesAlive = 100.0 // negative prior
	PriorPat29       = 15.0
	PriorPat3        = 10.0
	PriorAtari       = 2.0
	PriorDoubleAtari = 6.0 // should be bigger than 2*priorAtari
	PriorStabilizedStone = 4.0
	PriorNet         = 12.0
	PriorLooseNet    = 9.0
	PriorEdgeThreat  = 4.0 // reducing a group to two liberties located at the edge
	PriorFailedLadderAttack = 15.0
	PriorKillingSacrifice = 100.0
	PriorLargePattern     = 250.0 // multiplier for large pattern priors
	UrgentPatternScore    = 0.200 // raw score of a cfg-local pattern that surpresses non-local pattern scores...
	TenukiPatternScore    = 0.199 // ...unless they reach this value
)

const MaxStabilizedStones = 5

// Independent Hobot-C experiments. These are starting values, not tuned results.
const (
	NonUrgentCaptureScale = 0.5
	PriorRescuedStone     = 9.0
	MaxRescuedStones      = 5
	EarlySearchInterval   = 128
)
