package game

type CommandType string

const (
	CmdAddPlayer       CommandType = "add_player"
	CmdRemovePlayer    CommandType = "remove_player"
	CmdAddCompany      CommandType = "add_company"
	CmdRemoveCompany   CommandType = "remove_company"
	CmdSetValue        CommandType = "set_value"
	CmdAdjustCash      CommandType = "adjust_cash"
	CmdTransferCash    CommandType = "transfer_cash"
	CmdBuyShares       CommandType = "buy_shares"
	CmdSellShares      CommandType = "sell_shares"
	CmdShortShares     CommandType = "short_shares"
	CmdPayDividends    CommandType = "pay_dividends"
	CmdPayRevenue      CommandType = "pay_revenue" // Unified revenue command with decision
	CmdSetIncome       CommandType = "set_income"
	CmdNextRound       CommandType = "next_round"
	CmdSetBankSize     CommandType = "set_bank_size"
	CmdSetRounding     CommandType = "set_rounding"
	CmdToggleCredits   CommandType = "toggle_credits"
	CmdSplitShares     CommandType = "split_shares"
	CmdSetSharesToBank CommandType = "set_shares_to_bank"
	CmdUndo            CommandType = "undo"
	CmdSetVariant      CommandType = "set_variant"
	CmdSetPar          CommandType = "set_par" // 18USA IPO: CO par <amount>
	// Phase E engine commands (18USA)
	CmdLoan           CommandType = "loan"
	CmdRepay          CommandType = "repay"
	CmdInterest       CommandType = "interest"
	CmdMarkRed        CommandType = "mark_red"
	CmdLiquidate      CommandType = "liquidate"
	CmdEndGame        CommandType = "end_game"
	CmdConvert        CommandType = "convert"
	CmdMerge          CommandType = "merge"
	CmdTransferShares CommandType = "transfer_shares"
	CmdSetPhase       CommandType = "set_phase" // bookkeeping-only phase (1830/1846)
	CmdDraft          CommandType = "draft"     // 1846 private-company draft pick
	// Auction commands
	CmdSetOrder        CommandType = "set_order"
	CmdStartAuction    CommandType = "start_auction"
	CmdBuyPrivate      CommandType = "buy_private"
	CmdBidPrivate      CommandType = "bid_private"
	CmdPassAuction     CommandType = "pass"
	CmdResolveAuction  CommandType = "resolve_auction"
	CmdEndAuction      CommandType = "end_auction"
	CmdForceEndAuction CommandType = "force_end_auction"
)

type Command struct {
	Type   CommandType
	Params map[string]interface{}
}

type Result struct {
	Success      bool
	Message      string
	StateChanged bool
	Effects      []string // Optional per-command effect lines for the event log
	Actor        string   // Optional acting player/company override for the event log
}

func NewResult(success bool, message string, changed bool) *Result {
	return &Result{Success: success, Message: message, StateChanged: changed}
}
