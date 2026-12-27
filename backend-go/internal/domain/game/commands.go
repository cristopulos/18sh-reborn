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
	CmdMarkRed        CommandType = "mark_red"  // manual liquidation marker (tracker override)
	CmdClearRed       CommandType = "clear_red" // clear a pending RED marker before the AR
	CmdLiquidate      CommandType = "liquidate"
	CmdAcquire        CommandType = "acquire"
	CmdEndGame        CommandType = "end_game"
	CmdConvert        CommandType = "convert"
	CmdMerge          CommandType = "merge"
	CmdTransferShares CommandType = "transfer_shares"
	// Operating-round bookkeeping (user-driven turn tracking).
	CmdCompanyDone CommandType = "company_done" // <CO> done — finished its actions this OR
	// Private companies and turn order
	CmdRetiredSetOrder CommandType = "retired_set_order" // set_order removed with the private draft
	CmdBuyPrivate      CommandType = "buy_private"
	CmdClosePrivates   CommandType = "close_privates"
	// Player rotation order for the stock round.
	CmdSetTurnOrder CommandType = "set_turn_order" // order <p1> <p2> ...
	CmdPass         CommandType = "pass"           // <player> pass (stock round)
	// 1849 engine commands.
	CmdSetPhase          CommandType = "set_phase"           // phase 6H
	CmdCorpOrder         CommandType = "corp_order"          // corporder AFG ... | corporder random
	CmdSetOption         CommandType = "set_option"          // option bonds on|off
	CmdIssueShares       CommandType = "issue_shares"        // <CO> issue <n>
	CmdRedeemShares      CommandType = "redeem_shares"       // <CO> redeem <n>
	CmdBuyPrivateCompany CommandType = "buy_private_company" // <CO> buy <private> <price>
	CmdBuyToken          CommandType = "buy_token"           // <CO> buys token <CO> <price>
	CmdEToken            CommandType = "e_token"             // <CO> etoken
	CmdBankrupt          CommandType = "bankrupt"            // bankrupt <CO>
	CmdRescue            CommandType = "rescue"              // <player> rescue
	CmdLastCert          CommandType = "last_cert"           // lastcert <CO> <holder>
	// 1862 engine commands.
	CmdTokens    CommandType = "tokens"    // <CO> tokens <n>
	CmdTrainless CommandType = "trainless" // <CO> trainless
	CmdHudson    CommandType = "hudson"    // <CO> hudson <revenue>
	CmdRefinance CommandType = "refinance" // <CO> refinance
	CmdLNER      CommandType = "lner"      // lner
	// 1860 engine commands.
	CmdExchange     CommandType = "exchange"      // <player> exchange <private>
	CmdBuyTrain     CommandType = "buy_train"     // <CO> train <type> [<price> from <CO>]
	CmdDiscardTrain CommandType = "discard_train" // <CO> discard <type>
	// CmdInvalid is a recognised command with a malformed argument; it carries
	// the reason in Params["error"] and is always rejected.
	CmdInvalid CommandType = "invalid"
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
	// PrivateResale marks a private sold between players: it takes no turn.
	PrivateResale bool
}

func NewResult(success bool, message string, changed bool) *Result {
	return &Result{Success: success, Message: message, StateChanged: changed}
}
