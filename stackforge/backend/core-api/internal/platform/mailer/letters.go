package mailer

import "fmt"

// Готовые письма платформы: тексты живут здесь, а не у вызывающих, чтобы все
// письма выглядели одинаково и их можно было посмотреть разом (см. preview_test.go).

// VerifyEmail — подтверждение почты (ссылка действует 24 часа).
func VerifyEmail(link string) (subject string, msg Message) {
	return "Подтверждение почты — StackForge", Compose(Letter{
		Preheader:  "Подтвердите почту, чтобы завершить регистрацию",
		Title:      "Подтвердите почту",
		Paragraphs: []string{"Нажмите на кнопку, чтобы подтвердить адрес электронной почты вашего аккаунта StackForge."},
		Button:     &Button{Label: "Подтвердить почту", URL: link},
		Note:       "Ссылка действует 24 часа. Если вы не регистрировались на StackForge — просто проигнорируйте это письмо.",
	})
}

// PasswordReset — восстановление пароля (ссылка действует 30 минут).
func PasswordReset(link string) (subject string, msg Message) {
	return "Восстановление пароля — StackForge", Compose(Letter{
		Preheader:  "Ссылка для установки нового пароля",
		Title:      "Восстановление пароля",
		Paragraphs: []string{"Мы получили запрос на смену пароля вашего аккаунта. Нажмите на кнопку, чтобы задать новый пароль."},
		Button:     &Button{Label: "Задать новый пароль", URL: link},
		Note:       "Ссылка действует 30 минут. Если вы не запрашивали восстановление пароля — просто проигнорируйте это письмо, пароль не изменится.",
	})
}

// ConfirmNewEmail — подтверждение нового адреса почты (уходит на новый адрес).
func ConfirmNewEmail(link string) (subject string, msg Message) {
	return "Подтверждение новой почты — StackForge", Compose(Letter{
		Preheader:  "Подтвердите новый адрес почты аккаунта",
		Title:      "Подтвердите новую почту",
		Paragraphs: []string{"Вы запросили смену почты аккаунта StackForge на этот адрес. Нажмите на кнопку, чтобы подтвердить смену."},
		Button:     &Button{Label: "Подтвердить новую почту", URL: link},
		Note:       "Ссылка действует 24 часа. Если вы этого не делали — просто проигнорируйте письмо, почта аккаунта не изменится.",
	})
}

// EmailChangeRequested — уведомление на прежний адрес о запросе смены почты.
func EmailChangeRequested(newEmail string) (subject string, msg Message) {
	return "Запрошена смена почты — StackForge", Compose(Letter{
		Preheader:  "Для вашего аккаунта запрошена смена почты",
		Title:      "Запрошена смена почты",
		Paragraphs: []string{fmt.Sprintf("Для вашего аккаунта StackForge запрошена смена почты на %s. Пока новый адрес не подтверждён, ничего не изменится.", newEmail)},
		Note:       "Если это были не вы — смените пароль и завершите чужие сессии в настройках.",
	})
}

// EmailChanged — уведомление на прежний адрес о том, что почта изменена.
func EmailChanged(newEmail string) (subject string, msg Message) {
	return "Почта аккаунта изменена — StackForge", Compose(Letter{
		Preheader:  "Почта вашего аккаунта изменена",
		Title:      "Почта аккаунта изменена",
		Paragraphs: []string{fmt.Sprintf("Почта вашего аккаунта StackForge изменена на %s.", newEmail)},
		Note:       "Если это были не вы — срочно обратитесь к администратору платформы.",
	})
}

// AccountDeleted — уведомление об удалении аккаунта.
func AccountDeleted() (subject string, msg Message) {
	return "Аккаунт удалён — StackForge", Compose(Letter{
		Preheader:  "Ваш аккаунт удалён вместе с данными",
		Title:      "Аккаунт удалён",
		Paragraphs: []string{"Ваш аккаунт StackForge удалён вместе с данными."},
		Note:       "Если это были не вы — обратитесь к администратору платформы.",
	})
}

// CourseInvite — приглашение на курс.
func CourseInvite(courseTitle, link string) (subject string, msg Message) {
	return fmt.Sprintf("Приглашение на курс «%s» — StackForge", courseTitle), Compose(Letter{
		Preheader:  fmt.Sprintf("Вас пригласили на курс «%s»", courseTitle),
		Title:      "Приглашение на курс",
		Paragraphs: []string{fmt.Sprintf("Вас пригласили на курс «%s» на платформе StackForge. Нажмите на кнопку, чтобы принять приглашение.", courseTitle)},
		Button:     &Button{Label: "Принять приглашение", URL: link},
		Note:       "Если вы не ожидали этого письма — просто проигнорируйте его.",
	})
}

// Notification — письмо-уведомление платформы (урок открылся, срок скоро, оценка
// преподавателя и т. п.): заголовок и текст те же, что в колокольчике; кнопка ведёт на
// связанную страницу, сноска — как отключить такие письма. link и settingsURL —
// абсолютные адреса.
func Notification(title, body, link, settingsURL string) (subject string, msg Message) {
	l := Letter{
		Preheader:  body,
		Title:      title,
		Paragraphs: []string{body},
		Note:       fmt.Sprintf("Вы получили это письмо, потому что включили такие уведомления в настройках StackForge. Отключить: %s", settingsURL),
	}
	if link != "" {
		l.Button = &Button{Label: "Открыть", URL: link}
	}
	return title + " — StackForge", Compose(l)
}

// DigestLine — одно уведомление дайджеста; URL — абсолютный адрес или пусто.
type DigestLine struct {
	Title string
	Body  string
	URL   string
}

// Digest — письмо-дайджест: накопленные за день уведомления одним списком.
func Digest(lines []DigestLine, settingsURL string) (subject string, msg Message) {
	items := make([]Item, len(lines))
	for i, l := range lines {
		items[i] = Item(l)
	}
	n := len(lines)
	count := fmt.Sprintf("%d уведомлений", n)
	switch {
	case n%10 == 1 && n%100 != 11:
		count = fmt.Sprintf("%d уведомление", n)
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 10 || n%100 >= 20):
		count = fmt.Sprintf("%d уведомления", n)
	}
	return "Дайджест StackForge: " + count, Compose(Letter{
		Preheader: count + " за последние сутки",
		Title:     "Что нового на StackForge",
		Items:     items,
		Note:      fmt.Sprintf("Вы выбрали получать уведомления одним письмом в день. Изменить: %s", settingsURL),
	})
}
