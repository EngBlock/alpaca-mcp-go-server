# Alpaca SDK Coverage

This report records execution ownership for all 69 MCP tools against
`github.com/alpacahq/alpaca-trade-api-go/v3` **v3.11.0**. Routing is fail-closed:
tools without a declared route are rejected, and SDK failures never retry through HTTP.

HTTP reason codes:

- `no_sdk_method`: the SDK has no method for the endpoint.
- `sdk_drops_response_body`: the SDK discards response fields or the complete response body.
- `sdk_model_incomplete`: the SDK response model cannot preserve fields returned by the API.
- `unsafe_sdk_request_model`: the SDK request model changes omission, precision, or body semantics.
- `cursor_contract`: the SDK drains pages or drops the caller/response cursor.
- `unsupported_parameters`: the SDK method cannot express all tool parameters.

| Tool | Backend | HTTP reason | HTTP trigger |
|---|---|---|---|
| `add_asset_to_watchlist_by_id` | HTTP | `sdk_model_incomplete` | always |
| `cancel_all_orders` | HTTP | `sdk_drops_response_body` | always |
| `cancel_order_by_id` | SDK | | |
| `close_all_positions` | HTTP | `sdk_drops_response_body` | always |
| `close_position` | HTTP | `sdk_model_incomplete` | always |
| `create_locate` | HTTP | `no_sdk_method` | always |
| `create_watchlist` | conditional | `sdk_model_incomplete` | symbols omitted or null; non-empty symbols |
| `delete_watchlist_by_id` | SDK | | |
| `do_not_exercise_options_position` | HTTP | `no_sdk_method` | always |
| `exercise_options_position` | HTTP | `no_sdk_method` | always |
| `get_account_activities` | HTTP | `sdk_model_incomplete` | always |
| `get_account_activities_by_type` | HTTP | `sdk_model_incomplete` | always |
| `get_account_config` | HTTP | `sdk_model_incomplete` | always |
| `get_account_info` | HTTP | `sdk_model_incomplete` | always |
| `get_all_assets` | HTTP | `sdk_model_incomplete` | always |
| `get_all_positions` | HTTP | `sdk_model_incomplete` | always |
| `get_asset` | HTTP | `sdk_model_incomplete` | always |
| `get_calendar` | HTTP | `sdk_model_incomplete` | always |
| `get_clock` | SDK | | |
| `get_corporate_action_announcement` | HTTP | `sdk_model_incomplete` | always |
| `get_corporate_action_announcements` | HTTP | `sdk_model_incomplete` | always |
| `get_corporate_actions` | HTTP | `cursor_contract` | always |
| `get_crypto_bars` | HTTP | `cursor_contract` | always |
| `get_crypto_latest_bar` | SDK | | |
| `get_crypto_latest_orderbook` | HTTP | `no_sdk_method` | always |
| `get_crypto_latest_quote` | SDK | | |
| `get_crypto_latest_trade` | SDK | | |
| `get_crypto_quotes` | HTTP | `cursor_contract` | always |
| `get_crypto_snapshot` | SDK | | |
| `get_crypto_trades` | HTTP | `cursor_contract` | always |
| `get_fixed_income_latest_quotes` | HTTP | `no_sdk_method` | always |
| `get_index_latest_values` | HTTP | `no_sdk_method` | always |
| `get_index_values` | HTTP | `no_sdk_method` | always |
| `get_locate` | HTTP | `no_sdk_method` | always |
| `get_locate_quotes` | HTTP | `no_sdk_method` | always |
| `get_locates` | HTTP | `no_sdk_method` | always |
| `get_market_movers` | HTTP | `no_sdk_method` | always |
| `get_most_active_stocks` | HTTP | `no_sdk_method` | always |
| `get_news` | HTTP | `cursor_contract` | always |
| `get_open_position` | HTTP | `sdk_model_incomplete` | always |
| `get_option_bars` | HTTP | `cursor_contract` | always |
| `get_option_chain` | HTTP | `cursor_contract` | always |
| `get_option_contract` | HTTP | `sdk_model_incomplete` | always |
| `get_option_contracts` | HTTP | `cursor_contract` | always |
| `get_option_exchange_codes` | HTTP | `no_sdk_method` | always |
| `get_option_latest_quote` | SDK | | |
| `get_option_latest_trade` | SDK | | |
| `get_option_snapshot` | HTTP | `cursor_contract` | always |
| `get_option_trades` | HTTP | `cursor_contract` | always |
| `get_order_by_client_id` | HTTP | `sdk_model_incomplete` | always |
| `get_order_by_id` | HTTP | `sdk_model_incomplete` | always |
| `get_orders` | HTTP | `sdk_model_incomplete` | always |
| `get_portfolio_history` | HTTP | `unsupported_parameters` | always |
| `get_stock_bars` | HTTP | `cursor_contract` | always |
| `get_stock_latest_bar` | HTTP | `sdk_drops_response_body` | always |
| `get_stock_latest_quote` | HTTP | `sdk_drops_response_body` | always |
| `get_stock_latest_trade` | HTTP | `sdk_model_incomplete` | always |
| `get_stock_quotes` | HTTP | `cursor_contract` | always |
| `get_stock_snapshot` | HTTP | `sdk_model_incomplete` | always |
| `get_stock_trades` | HTTP | `cursor_contract` | always |
| `get_watchlist_by_id` | HTTP | `sdk_model_incomplete` | always |
| `get_watchlists` | HTTP | `sdk_model_incomplete` | always |
| `place_crypto_order` | HTTP | `unsafe_sdk_request_model` | always |
| `place_option_order` | HTTP | `unsafe_sdk_request_model` | always |
| `place_stock_order` | HTTP | `unsafe_sdk_request_model` | always |
| `remove_asset_from_watchlist_by_id` | HTTP | `sdk_drops_response_body` | always |
| `replace_order_by_id` | HTTP | `unsafe_sdk_request_model` | always |
| `update_account_config` | HTTP | `sdk_model_incomplete` | always |
| `update_watchlist_by_id` | HTTP | `unsafe_sdk_request_model` | always |

Totals: **9 SDK-only**, **1 conditional**, **59 HTTP-only**.

The placement tools remain HTTP-owned because v3.11.0 serializes omitted request
fields as JSON `null` (including option `legs`) and normalizes decimal strings.
The HTTP adapter preserves the established omission and decimal-precision contract.

## Cancellation Limitation

The upstream SDK does not accept caller contexts for REST calls. The MCP request returns
when its context is canceled, but an in-flight SDK request can continue internally until
the shared HTTP client's 30-second timeout. The server never retries that request through
HTTP; callers should still confirm state before repeating a canceled mutating operation.
