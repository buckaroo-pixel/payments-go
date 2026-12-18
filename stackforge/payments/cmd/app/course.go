package main

import (
	"fmt"
	"net/http"
	"strconv"
)

func (a *app) courseCheckout(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	order, e := strconv.ParseInt(q.Get("sfOrder"), 10, 64)
	price, err := strconv.ParseInt(q.Get("amount"), 10, 32)
	if gateway() != "mock" || e != nil || err != nil || order < 1 || price < 1 {
		http.Error(w, "Invalid demo order", 400)
		return
	}
	ref := fmt.Sprintf("sf-%d-%d", order, price)
	_, err = a.db.Exec(r.Context(), "INSERT INTO orders(id,amount,currency) VALUES($1,$2,'RUB') ON CONFLICT DO NOTHING", ref, price*100)
	if err != nil {
		a.internal(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	item := product{ID: ref, Name: q.Get("title"), Price: price}
	_ = checkoutTemplate.Execute(w, shopView{[]product{item}, gateway()})
}

