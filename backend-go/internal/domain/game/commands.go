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
}

func NewResult(success bool, message string, changed bool) *Result {
	return &Result{Success: success, Message: message, StateChanged: changed}
}
