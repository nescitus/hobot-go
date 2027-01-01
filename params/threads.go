package params

// SearchThreads is the number of concurrent playout workers.
// One preserves the original serial search and its seeded random sequence.
// Change only between searches.
var SearchThreads = 4

// VirtualLossVisits temporarily treats each outstanding rollout as this many
// losses during selection. It never changes actual visits, wins or AMAF.
const VirtualLossVisits = 3
