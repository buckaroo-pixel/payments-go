package main

import (
	"fmt"
	"github.com/phpdave11/gofpdf"
	"golang.org/x/image/font/gofont/goregular"
	"io"
)

func (p payment) paymentLabel() string {
	if p.Gateway == "yookassa_live" {
		return "ЮKassa · Оплата прошла успешно"
	}
	return "Тестовая оплата · деньги не списывались"
}
func writePDF(out io.Writer, p payment) error {
	pdf := gofpdf.New("P", "mm", "A5", "")
	pdf.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	pdf.AddPage()
	pdf.SetMargins(14, 14, 14)
	pdf.SetXY(14, 16)
	pdf.SetTextColor(21, 77, 55)
	line := func(size float64, s string) {
		pdf.SetFont("Go", "", size)
		pdf.MultiCell(120, 9, s, "", "L", false)
	}
	line(14, "КОНТУР")
	pdf.Ln(6)
	line(21, "Подтверждение оплаты")
	line(24, fmt.Sprintf("%d.%02d %s", p.Amount/100, p.Amount%100, p.Currency))
	pdf.Ln(6)
	method := "Банковская карта"
	if p.Method == "sbp" {
		method = "СБП по QR-коду"
	}
	for _, row := range [][2]string{{"Заказ", p.OrderID}, {"Платёж", p.ID}, {"Способ оплаты", method}} {
		pdf.SetTextColor(88, 105, 95)
		line(10, row[0])
		pdf.SetTextColor(23, 36, 30)
		line(12, row[1])
		pdf.Ln(3)
	}
	pdf.Ln(5)
	line(10, p.paymentLabel())
	line(10, "Документ не является кассовым чеком.")
	return pdf.Output(out)
}
