package main

import (
	"fmt"
	"github.com/phpdave11/gofpdf"
	"golang.org/x/image/font/gofont/goregular"
	"io"
	"strings"
	"time"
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
	pdf.SetMargins(12, 10, 12)
	pdf.SetAutoPageBreak(false, 0)
	pdf.AddPage()
	line := func(size, h float64, text, align string) {
		pdf.SetFont("Go", "", size)
		pdf.MultiCell(124, h, text, "", align, false)
	}
	rule := func() {
		pdf.Ln(3)
		pdf.SetDashPattern([]float64{2, 2}, 0)
		pdf.SetDrawColor(146, 146, 165)
		pdf.Line(12, pdf.GetY(), 136, pdf.GetY())
		pdf.SetDashPattern(nil, 0)
		pdf.Ln(4)
	}
	muted := func() { pdf.SetTextColor(93, 93, 113) }
	row := func(label, value string) {
		muted()
		line(10, 5, label, "L")
		pdf.SetTextColor(23, 23, 31)
		line(13, 7, value, "L")
		pdf.Ln(2)
	}
	pdf.SetTextColor(49, 46, 129)
	line(22, 11, ">_ StackForge", "C")
	line(13, 7, "Подтверждение оплаты", "C")
	muted()
	line(10, 6, p.paymentLabel(), "C")
	rule()
	operation := "Оплата заказа"
	if strings.HasPrefix(p.OrderID, "sf-") {
		operation = "Оплата доступа к курсу"
	}
	row("Операция", operation)
	if !p.CreatedAt.IsZero() {
		row("Платёж создан", p.CreatedAt.In(time.FixedZone("MSK", 10800)).Format("02.01.2006  15:04:05")+" (МСК)")
	}
	method := "Банковская карта"
	if p.Method == "sbp" {
		method = "СБП по QR-коду"
	}
	row("Способ оплаты", method)
	row("Сумма", fmt.Sprintf("%d,%02d %s", p.Amount/100, p.Amount%100, p.Currency))
	rule()
	row("Номер заказа", p.OrderID)
	row("Номер платежа", p.ID)
	rule()
	muted()
	line(10, 6, "Документ не является кассовым чеком.", "C")
	pdf.Ln(6)
	pdf.SetDrawColor(49, 46, 129)
	pdf.SetTextColor(49, 46, 129)
	pdf.SetLineWidth(.5)
	pdf.Rect(24, pdf.GetY(), 100, 15, "D")
	status := "Оплата подтверждена"
	if p.Gateway != "yookassa_live" {
		status = "ДЕМО  /  Без списания денег"
	}
	line(14, 15, status, "C")
	return pdf.Output(out)
}
