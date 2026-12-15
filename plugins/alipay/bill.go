package alipay

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/httpclient"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// maxBillBytes bounds a downloaded archive and each file inside it.
const maxBillBytes = 64 << 20

// billZone is the zone Alipay cuts statement days in.
var billZone = time.FixedZone("CST", 8*3600)

// BillRow is one line of Alipay's business statement (业务明细). Amounts are
// in fen; a refund line's Amount is negative on the statement and returned
// as it is.
type BillRow struct {
	TradeNo    string
	OutTradeNo string
	// Type is the statement's business type: 交易 (trade), 退款 (refund) or other.
	Type string
	// RefundNo is the refund request number (out_request_no) of a refund line.
	RefundNo   string
	Amount     int64
	Fee        int64
	CreatedAt  string
	FinishedAt string
}

// IsTrade and IsRefund tell the statement's business types apart.
func (r BillRow) IsTrade() bool  { return r.Type == "交易" }
func (r BillRow) IsRefund() bool { return r.Type == "退款" }

// DownloadBill fetches the business statement of one day (Beijing time) with
// alipay.data.dataservice.bill.downloadurl.query, downloads its archive and
// parses it. A day without a statement yields no rows; yesterday's statement
// is ready the next morning.
func DownloadBill(ctx context.Context, cfg Config, day time.Time) ([]BillRow, error) {
	if !cfg.Enabled() {
		return nil, errors.New("alipay: app credentials missing")
	}
	biz := map[string]any{"bill_type": "trade", "bill_date": day.In(billZone).Format("2006-01-02")}
	var out struct {
		URL string `json:"bill_download_url"`
	}
	if err := call(ctx, cfg, "alipay.data.dataservice.bill.downloadurl.query", biz, "", &out); err != nil {
		var api *APIError
		if errors.As(err, &api) && strings.Contains(api.SubCode, "bill_not_exist") {
			return nil, nil
		}
		return nil, err
	}
	link, err := url.Parse(out.URL)
	if err != nil || link.Scheme != "https" || link.Host == "" {
		return nil, fmt.Errorf("alipay: bad bill download url %q", out.URL)
	}
	res, err := withSafeTransport(httpclient.Timeout(60*time.Second)).Get(ctx, out.URL)
	if err != nil {
		return nil, err
	}
	if !res.Successful() {
		return nil, fmt.Errorf("alipay: bill download http %d", res.Status)
	}
	return ParseBillArchive(res.Body)
}

// ParseBillArchive reads the zip Alipay serves: the detail CSV is the file
// with a 业务明细 header, whatever its name (names are GBK in older archives).
func ParseBillArchive(archive []byte) ([]BillRow, error) {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, fmt.Errorf("alipay: bill is not a zip: %w", err)
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(strings.ToLower(f.Name), ".csv") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxBillBytes+1))
		rc.Close()
		if err != nil {
			return nil, err
		}
		if len(data) > maxBillBytes {
			return nil, errors.New("alipay: bill file too large")
		}
		rows, ok, err := ParseBill(data)
		if err != nil {
			return nil, err
		}
		if ok {
			return rows, nil
		}
	}
	return nil, errors.New("alipay: no business statement in the archive")
}

// ParseBill reads one statement CSV. ok is false when the file is not the
// business statement (the summary file has other columns).
func ParseBill(data []byte) (rows []BillRow, ok bool, err error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		if data, err = simplifiedchinese.GBK.NewDecoder().Bytes(data); err != nil {
			return nil, false, err
		}
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comment = '#'
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true

	var columns map[string]int
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, false, err
		}
		if columns == nil {
			c := map[string]int{}
			for i, name := range record {
				c[headerName(name)] = i
			}
			if _, hasTrade := c["支付宝交易号"]; !hasTrade {
				continue
			}
			if _, hasType := c["业务类型"]; !hasType {
				continue
			}
			columns = c
			continue
		}
		cell := func(name string) string {
			if i, found := columns[name]; found && i < len(record) {
				return strings.TrimSpace(record[i])
			}
			return ""
		}
		if cell("支付宝交易号") == "" && cell("商户订单号") == "" {
			continue
		}
		amount, err := yuanToFen(cell("订单金额"))
		if err != nil {
			return nil, false, err
		}
		fee, err := yuanToFen(cell("服务费"))
		if err != nil {
			return nil, false, err
		}
		rows = append(rows, BillRow{
			TradeNo: cell("支付宝交易号"), OutTradeNo: cell("商户订单号"), Type: cell("业务类型"),
			RefundNo: cell("退款批次号/请求号"), Amount: amount, Fee: fee,
			CreatedAt: cell("创建时间"), FinishedAt: cell("完成时间"),
		})
	}
	return rows, columns != nil, nil
}

// headerName drops the unit suffix: "订单金额（元）" is "订单金额".
func headerName(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "\ufeff"))
	for _, unit := range []string{"（元）", "(元)"} {
		s = strings.TrimSuffix(s, unit)
	}
	return s
}

// yuanToFen parses a statement amount, which may be negative; blank is zero.
func yuanToFen(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	if rest, neg := strings.CutPrefix(s, "-"); neg {
		fen, err := YuanToFen(rest)
		return -fen, err
	}
	return YuanToFen(s)
}
