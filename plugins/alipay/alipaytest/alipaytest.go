// Package alipaytest signs Alipay notifications and responses, and checks
// request signatures, so tests can play Alipay without the network.
package alipaytest

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Keys are an application key pair and a stand-in for Alipay's own pair.
type Keys struct {
	AppPrivatePEM   string
	AppPublicPEM    string
	AlipayPublicPEM string
	alipayPrivate   *rsa.PrivateKey
}

var (
	once   sync.Once
	shared Keys
)

// NewKeys returns RSA key pairs, generated once per test binary.
func NewKeys(t testing.TB) Keys {
	t.Helper()
	once.Do(func() {
		app, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		ali, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		priv, _ := x509.MarshalPKCS8PrivateKey(app)
		apub, _ := x509.MarshalPKIXPublicKey(&app.PublicKey)
		lpub, _ := x509.MarshalPKIXPublicKey(&ali.PublicKey)
		shared = Keys{
			AppPrivatePEM:   string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: priv})),
			AppPublicPEM:    string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: apub})),
			AlipayPublicPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: lpub})),
			alipayPrivate:   ali,
		}
	})
	return shared
}

func content(p map[string]string, skip ...string) string {
	keys := make([]string, 0, len(p))
	for k, v := range p {
		if v == "" || k == "sign" || contains(skip, k) {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + p[k]
	}
	return strings.Join(parts, "&")
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func (k Keys) alipaySign(s string) string {
	sum := sha256.Sum256([]byte(s))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, k.alipayPrivate, crypto.SHA256, sum[:])
	return base64.StdEncoding.EncodeToString(sig)
}

// Notification signs form fields as Alipay would POST them.
func (k Keys) Notification(fields map[string]string) url.Values {
	signed := map[string]string{"sign_type": "RSA2"}
	for key, v := range fields {
		signed[key] = v
	}
	form := url.Values{}
	for key, v := range signed {
		form.Set(key, v)
	}
	form.Set("sign", k.alipaySign(content(signed, "sign_type")))
	return form
}

// Response builds the signed envelope Alipay answers a method call with.
func (k Keys) Response(method string, node map[string]any) []byte {
	raw, _ := json.Marshal(node)
	key := strings.ReplaceAll(method, ".", "_") + "_response"
	return []byte(fmt.Sprintf(`{%q:%s,"sign":%q}`, key, raw, k.alipaySign(string(raw))))
}

// VerifyRequest checks the application's signature on request parameters (a
// form body or a page-pay URL's query).
func (k Keys) VerifyRequest(params url.Values) error {
	flat := map[string]string{}
	for key := range params {
		flat[key] = params.Get(key)
	}
	block, _ := pem.Decode([]byte(k.AppPublicPEM))
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(flat["sign"])
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(content(flat)))
	if err := rsa.VerifyPKCS1v15(pub.(*rsa.PublicKey), crypto.SHA256, sum[:], sig); err != nil {
		return fmt.Errorf("bad request signature: %w", err)
	}
	return nil
}

// billColumns are the columns of the business statement (业务明细).
var billColumns = []string{
	"支付宝交易号", "商户订单号", "业务类型", "商品名称", "创建时间", "完成时间", "门店编号", "门店名称", "操作员", "终端号",
	"对方账户", "订单金额（元）", "商家实收（元）", "支付宝红包（元）", "集分宝（元）", "支付宝优惠（元）", "商家优惠（元）",
	"券核销金额（元）", "券名称", "商家红包消费金额（元）", "卡消费金额（元）", "退款批次号/请求号", "服务费（元）", "分润（元）", "备注",
}

// BillArchive builds the zip Alipay serves for a day: the business statement
// (cells keyed by column name without the （元） unit, e.g. "订单金额") and its
// summary file, GBK-encoded like Alipay's own.
func BillArchive(rows ...map[string]string) []byte {
	var b strings.Builder
	b.WriteString("#支付宝业务明细查询\n#账号：[2088000000000000]\n")
	b.WriteString("#---------------------------------业务明细列表----------------------------------------\n")
	b.WriteString(strings.Join(billColumns, ",") + "\n")
	for _, row := range rows {
		cells := make([]string, len(billColumns))
		for i, name := range billColumns {
			cells[i] = row[strings.TrimSuffix(name, "（元）")] + "\t"
		}
		b.WriteString(strings.Join(cells, ",") + "\n")
	}
	b.WriteString("#-----------------------------------------业务明细列表结束------------------------------------\n")
	b.WriteString("#交易合计：1笔，商家实收共0.00元\n")

	gbk := func(s string) []byte {
		out, _ := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
		return out
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range map[string]string{
		"20880000000000000156_20260101_业务明细(汇总).csv": "#支付宝业务汇总查询\n收入笔数,收入金额（元）,支出笔数,支出金额（元）\n1,0.00,0,0.00\n",
		"20880000000000000156_20260101_业务明细.csv":     b.String(),
	} {
		w, _ := zw.Create(name)
		w.Write(gbk(content))
	}
	zw.Close()
	return buf.Bytes()
}
