package wechatpay

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// billZone is the zone WeChat cuts statement days in.
var billZone = time.FixedZone("CST", 8*3600)

// BillRow is one line of WeChat's trade statement. Amounts are in fen.
type BillRow struct {
	Time          string
	TransactionID string
	OutTradeNo    string
	// TradeState is SUCCESS, REFUND or REVOKED.
	TradeState string
	Currency   string
	// Total is the order amount; Fee the channel's fee for the line.
	Total, Fee int64
	// A refund line carries the refund's numbers: RefundState is SUCCESS,
	// PROCESSING, CHANGE or REFUNDCLOSE.
	RefundID, OutRefundNo, RefundState string
	RefundAmount                       int64
}

// IsRefund reports whether the line is a refund rather than a collect.
func (r BillRow) IsRefund() bool { return r.OutRefundNo != "" }

// DownloadBill fetches the trade statement of one day (WeChat's Beijing-time
// day containing day) and parses it. A day with no statement yields no rows;
// today's statement is not ready until the next morning and is an error.
func DownloadBill(ctx context.Context, cfg Config, day time.Time) ([]BillRow, error) {
	if !cfg.Enabled() {
		return nil, errors.New("wechatpay: merchant credentials missing")
	}
	date := day.In(billZone).Format("2006-01-02")
	path := "/v3/bill/tradebill?bill_date=" + date + "&bill_type=ALL"
	var link struct {
		DownloadURL string `json:"download_url"`
		HashType    string `json:"hash_type"`
		HashValue   string `json:"hash_value"`
	}
	if err := call(ctx, cfg, http.MethodGet, path, nil, &link); err != nil {
		var api *APIError
		if errors.As(err, &api) && api.Code == "NO_STATEMENT_EXIST" {
			return nil, nil
		}
		return nil, err
	}

	target, err := url.Parse(link.DownloadURL)
	base, baseErr := url.Parse(cfg.APIBase)
	if err != nil || baseErr != nil || target.Host == "" || target.Host != base.Host {
		return nil, fmt.Errorf("wechatpay: bill download url %q is not on the API host", link.DownloadURL)
	}
	res, err := send(ctx, cfg, http.MethodGet, link.DownloadURL, target.RequestURI(), nil)
	if err != nil {
		return nil, err
	}
	if err := checkBillHash(link.HashType, link.HashValue, res.Body); err != nil {
		return nil, err
	}
	return ParseBill(res.Body)
}

func checkBillHash(kind, want string, body []byte) error {
	var got string
	switch strings.ToUpper(kind) {
	case "SHA1":
		sum := sha1.Sum(body)
		got = hex.EncodeToString(sum[:])
	case "SHA256":
		sum := sha256.Sum256(body)
		got = hex.EncodeToString(sum[:])
	default:
		return fmt.Errorf("wechatpay: unsupported bill hash %q", kind)
	}
	if !strings.EqualFold(got, want) {
		return errors.New("wechatpay: bill hash mismatch")
	}
	return nil
}

// ParseBill reads a trade statement: a header line, then one line per order
// or refund with every value led by a backtick, then a summary that is left
// out.
func ParseBill(body []byte) ([]BillRow, error) {
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)

	var columns map[string]int
	var rows []BillRow
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if columns == nil {
			columns = map[string]int{}
			for i, name := range strings.Split(line, ",") {
				columns[strings.TrimSpace(name)] = i
			}
			if _, ok := columns["商户订单号"]; !ok {
				return nil, errors.New("wechatpay: unrecognised bill header")
			}
			continue
		}
		// The summary has its own header line, which does not start with a backtick.
		if !strings.HasPrefix(line, "`") {
			break
		}
		cells := strings.Split(strings.TrimPrefix(line, "`"), ",`")
		cell := func(name string) string {
			if i, ok := columns[name]; ok && i < len(cells) {
				return strings.TrimSpace(cells[i])
			}
			return ""
		}
		total, err := yuanToFen(cell("订单金额"))
		if err != nil {
			return nil, err
		}
		fee, err := yuanToFen(cell("手续费"))
		if err != nil {
			return nil, err
		}
		refund, err := yuanToFen(cell("退款金额"))
		if err != nil {
			return nil, err
		}
		rows = append(rows, BillRow{
			Time: cell("交易时间"), TransactionID: cell("微信订单号"), OutTradeNo: cell("商户订单号"),
			TradeState: cell("交易状态"), Currency: strings.ToUpper(cell("货币种类")),
			Total: total, Fee: fee,
			RefundID: cell("微信退款单号"), OutRefundNo: cell("商户退款单号"),
			RefundState: cell("退款状态"), RefundAmount: refund,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if columns == nil {
		return nil, errors.New("wechatpay: empty bill")
	}
	return rows, nil
}

// yuanToFen parses the statement's decimal yuan amount exactly; blank is zero.
func yuanToFen(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > 2 {
		return 0, fmt.Errorf("wechatpay: bad amount %q", s)
	}
	frac += strings.Repeat("0", 2-len(frac))
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("wechatpay: bad amount %q", s)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("wechatpay: bad amount %q", s)
	}
	fen := w*100 + f
	if neg {
		fen = -fen
	}
	return fen, nil
}
