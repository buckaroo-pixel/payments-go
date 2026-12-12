package main

import (
	"context"
	"html/template"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

type product struct {
	ID, Name, Description, Photo string
	Price                        int64
}

func (p product) DisplayPrice() string {
	price := strconv.FormatInt(p.Price, 10)
	if len(price) > 3 {
		price = price[:len(price)-3] + " " + price[len(price)-3:]
	}
	return price + " ₽"
}

var catalog = []product{
	{"order-1", "Кружка «Молоко»", "Глазурованная керамика", "mug", 1500},
	{"order-2", "Плед «Лён»", "Натуральный лён", "throw", 2500},
	{"order-3", "Свеча «Сумерки»", "Товар для проверки отказа в оплате", "candle", 99},
	{"order-5", "Набор «Тихий вечер»", "Кружка «Молоко» и плед «Лён»", "evening", 3700},
	{"order-8", "Чашка «Утро»", "Керамическая чашка для эспрессо, 90 мл", "espresso", 790},
	{"order-9", "Миска «Овёс»", "Керамическая миска для завтрака, 500 мл", "bowl", 1190},
	{"order-10", "Тарелка «Песок»", "Десертная тарелка из керамики, 18 см", "plate", 990},
	{"order-11", "Кувшин «Роса»", "Керамический кувшин для воды, 750 мл", "pitcher", 1890},
	{"order-12", "Салфетка «Мята»", "Льняная сервировочная салфетка, 40 × 40 см", "napkin", 450},
	{"order-13", "Полотенце «Туман»", "Льняное кухонное полотенце, 45 × 65 см", "towel", 690},
	{"order-14", "Скатерть «Поле»", "Льняная скатерть, 140 × 180 см", "tablecloth", 2890},
	{"order-15", "Свеча «Хвоя»", "Аромат ели и кедра, 120 г", "pine-candle", 890},
	{"order-16", "Свеча «Ваниль»", "Мягкий ванильный аромат, 160 г", "vanilla-candle", 1090},
	{"order-17", "Подсвечник «Тепло»", "Керамический подсвечник для чайной свечи", "candleholder", 590},
}

var (
	storefrontTemplate = template.Must(template.New("storefront").Parse(shopHTML))
	checkoutTemplate   = template.Must(template.New("checkout").Parse(checkoutHTML))
)

func isShopProduct(id string) bool {
	switch id {
	case "order-4", "order-6", "order-7":
		return true // Preserve API compatibility for previously available products.
	}
	for _, item := range catalog {
		if item.ID == id {
			return true
		}
	}
	return false
}

func seedCatalog(ctx context.Context, db *pgxpool.Pool) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	for _, item := range catalog {
		if _, err := tx.Exec(ctx, "INSERT INTO orders (id, amount, currency) VALUES ($1, $2, 'RUB') ON CONFLICT (id) DO NOTHING", item.ID, item.Price*100); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
