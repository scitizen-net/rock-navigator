package main

import (
	"strings"
	"sync/atomic"
)

type told string

func (t told) Error() string { return tr(string(t)) }

var language atomic.Value // "ru", "en" or "uk"

func currentLanguage() string {
	if l, ok := language.Load().(string); ok {
		return l
	}
	return "ru"
}

func setLanguage(choice string) {
	if choice == "auto" {
		choice = languageOf(systemLanguage())
	}
	language.Store(choice)
}

func languageKnown(choice string) bool {
	return choice == "auto" || choice == "ru" || choice == "en" || choice == "uk"
}

// languageOf understands "uk-UA" and "uk_UA.UTF-8".
func languageOf(locale string) string {
	name, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(locale), "_", "-"), "-")
	if name == "ru" || name == "uk" {
		return name
	}
	return "en"
}

func tr(s string) string {
	switch t := translations[s]; {
	case t[0] == "":
	case currentLanguage() == "en":
		return t[0]
	case currentLanguage() == "uk":
		return t[1]
	}
	return s
}

// decimal writes the fraction the way the language does.
func decimal(s string) string {
	if currentLanguage() == "en" {
		return s
	}
	return strings.Replace(s, ".", ",", 1)
}

func pageWords() map[string]string {
	out := map[string]string{}
	if currentLanguage() != "ru" {
		for s := range translations {
			out[s] = tr(s)
		}
	}
	return out
}

var translations = map[string][2]string{
	"неверное число":              {"wrong number", "неправильне число"},
	"слишком много строк состава": {"too many lines of composition", "забагато рядків складу"},
	"такой карты нет":             {"there is no such map", "такої карти немає"},
	"такой точки нет":             {"there is no such point", "такої точки немає"},
	"эта карта с другого шарда: лететь по ней сейчас нельзя":                                   {"this map is of another shard: you cannot fly by it now", "ця карта з іншого шарда: летіти за нею зараз не можна"},
	"базы на этой карте нет":                                                                   {"this map has no base", "бази на цій карті немає"},
	"позиция корабля неизвестна: введи r_DisplayInfo 2 или вставь координаты из /showlocation": {"the ship's position is unknown: enter r_DisplayInfo 2 or paste the coordinates from /showlocation", "позиція корабля невідома: введи r_DisplayInfo 2 або встав координати з /showlocation"},
	"не понял координаты: вставь строку из /showlocation целиком":                              {"cannot read the coordinates: paste the whole line from /showlocation", "не зрозумів координати: встав рядок із /showlocation повністю"},
	"шард неизвестен: зайди в игру":                                                            {"the shard is unknown: join the game", "шард невідомий: зайди в гру"},
	"на этой карте нет точек для маршрута":                                                     {"this map has no points for a route", "на цій карті немає точок для маршруту"},
	"не смог сохранить копию базы, ничего не удалено: %w":                                      {"could not save a copy of the base, nothing was deleted: %w", "не вдалося зберегти копію бази, нічого не видалено: %w"},
	"нет настроек":                    {"no settings", "немає налаштувань"},
	"неизвестная команда":             {"unknown command", "невідома команда"},
	"Нет координат":                   {"No coordinates", "Немає координат"},
	"рядом нет депозита":              {"no deposit nearby", "поруч немає депозиту"},
	"Депозит возвращён!":              {"Deposit restored!", "Депозит повернено!"},
	"Депозит удалён!":                 {"Deposit removed!", "Депозит видалено!"},
	"Депозитов нет":                   {"No deposits", "Депозитів немає"},
	"Карта другого шарда":             {"Map of another shard", "Карта іншого шарда"},
	"и ещё %d":                        {"and %d more", "і ще %d"},
	"Курс неизвестен":                 {"Course unknown", "Курс невідомий"},
	"Удаляешься, %.0f°":               {"Moving away, %.0f°", "Віддаляєшся, %.0f°"},
	"Отклонение %s, %.0f°":            {"Off course %s, %.0f°", "Відхилення %s, %.0f°"},
	"Курс верный, %.0f°":              {"On course, %.0f°", "Курс правильний, %.0f°"},
	"Сканирую депозит...":             {"Scanning deposit...", "Сканую депозит..."},
	"Депозит сохранён!":               {"Deposit saved!", "Депозит збережено!"},
	"Депозит уже есть в базе!":        {"Deposit already saved!", "Депозит уже є в базі!"},
	"Обновляю параметры:":             {"Updating values:", "Оновлюю параметри:"},
	" · масса %.0f":                   {" · mass %.0f", " · маса %.0f"},
	"база камней повреждена (%s): %w": {"the rock base is damaged (%s): %w", "база каменів пошкоджена (%s): %w"},
	" · расстояние ":                  {" · distance ", " · відстань "},
	"масса %.0f":                      {"mass %.0f", "маса %.0f"},
	"сопротивление %.0f%%":            {"resistance %.0f%%", "опір %.0f%%"},
	"нестабильность %.2f":             {"instability %.2f", "нестабільність %.2f"},
	"нужно название":                  {"a name is needed", "потрібна назва"},
	"Точка":                           {"Point", "Точка"},
	"Нет координат: r_DisplayInfo 2":  {"No coordinates: r_DisplayInfo 2", "Немає координат: r_DisplayInfo 2"},
	"На месте":                        {"Arrived", "На місці"},
	"Стоишь":                          {"Standing still", "Стоїш"},
	"Нос не на цели":                  {"Nose off the target", "Ніс не на цілі"},
	"Нос на цели":                     {"Nose on the target", "Ніс на цілі"},
	"Удаляешься от цели":              {"Moving away from the target", "Віддаляєшся від цілі"},
	"Курс верный":                     {"On course", "Курс правильний"},
	"Пройдёшь мимо на ":               {"You will miss by ", "Пройдеш повз на "},
	"Неверный курс, мимо на ":         {"Wrong course, off by ", "Неправильний курс, повз на "},
	"%.0f м":  {"%.0f m", "%.0f м"},
	"%.1f км": {"%.1f km", "%.1f км"},
	"%.0f км": {"%.0f km", "%.0f км"},
	"файл не похож на базу Rock Navigator":                                {"this file does not look like a Rock Navigator base", "файл не схожий на базу Rock Navigator"},
	"SCN Agent ещё запущен. Закрой его и запусти Rock Navigator ещё раз.": {"SCN Agent is still running. Close it and start Rock Navigator again.", "SCN Agent ще запущений. Закрий його і запусти Rock Navigator ще раз."},
	"Участок ": {"Sector ", "Ділянка "},
	"Шард ":    {"Shard ", "Шард "},
	"в Windows нет языка для распознавания текста (нужен английский языковой пакет)": {"Windows has no language for reading text (the English language pack is needed)", "у Windows немає мови для розпізнавання тексту (потрібен англійський мовний пакет)"},
	"Rock Navigator не отвечает. Запусти его ещё раз.":                               {"Rock Navigator does not answer. Start it again.", "Rock Navigator не відповідає. Запусти його ще раз."},
	" м":  {" m", " м"},
	" км": {" km", " км"},
	"Rock Navigator закрыт. Запусти его ещё раз.": {"Rock Navigator is closed. Start it again.", "Rock Navigator закрито. Запусти його ще раз."},
	"шард ":                 {"shard ", "шард "},
	"База не сохраняется: ": {"The base is not being saved: ", "База не зберігається: "},
	"Обновить до ":          {"Update to ", "Оновити до "},
	"Убрать маршрут":        {"Clear route", "Прибрати маршрут"},
	"Отменить цель":         {"Clear target", "Скасувати ціль"},
	"Проложить маршрут":     {"Plot route", "Прокласти маршрут"},
	"Карты":                 {"Maps", "Карти"},
	"точек ":                {"points ", "точок "},
	"собрано ":              {"collected ", "зібрано "},
	"другой шард":           {"another shard", "інший шард"},
	"шард не указан":        {"no shard", "шард не вказано"},
	"Здесь новое место. Карта появится с первым камнем.": {"This is a new place. The map appears with the first rock.", "Тут нове місце. Карта з’явиться з першим каменем."},
	"Новая карта":                    {"New map", "Нова карта"},
	"Название и описание":            {"Name and description", "Назва й опис"},
	"Сохранить в файл":               {"Save to file", "Зберегти у файл"},
	"Привязать к текущему шарду":     {"Link to the current shard", "Прив’язати до поточного шарда"},
	"Привязать карту?":               {"Link the map?", "Прив’язати карту?"},
	"Карта «":                        {"Map “", "Карта «"},
	"» будет показываться на шарде ": {"” will be shown on shard ", "» показуватиметься на шарді "},
	"«":                     {"“", "«"},
	"»":                     {"”", "»"},
	"Привязать":             {"Link", "Прив’язати"},
	"Загрузить из файла":    {"Load from file", "Завантажити з файлу"},
	"Очистить карту":        {"Clear map", "Очистити карту"},
	"Удалить карту":         {"Delete map", "Видалити карту"},
	"База":                  {"Base", "База"},
	" кг":                   {" kg", " кг"},
	"Депозитов ":            {"Deposits ", "Депозитів "},
	" · путь ":              {" · distance ", " · шлях "},
	"Лететь":                {"Fly", "Летіти"},
	"Переименовать":         {"Rename", "Перейменувати"},
	"Название базы":         {"Base name", "Назва бази"},
	"Удалить":               {"Delete", "Видалити"},
	"Удалить базу?":         {"Delete the base?", "Видалити базу?"},
	"Удалить депозит?":      {"Delete the deposit?", "Видалити депозит?"},
	". Все её камни: ":      {". All its rocks: ", ". Усі його камені: "},
	"Собрано: ":             {"Collected: ", "Зібрано: "},
	"Закрыть":               {"Close", "Закрити"},
	"Отмена":                {"Cancel", "Скасувати"},
	"Название":              {"Name", "Назва"},
	"Масса":                 {"Mass", "Маса"},
	"Сопротивление, %":      {"Resistance, %", "Опір, %"},
	"Нестабильность":        {"Instability", "Нестабільність"},
	"Объём, SCU":            {"Volume, SCU", "Об’єм, SCU"},
	"Заметка":               {"Note", "Нотатка"},
	"Снимок панели сканера": {"Picture of the scanner panel", "Знімок панелі сканера"},
	"Доля":                  {"Share", "Частка"},
	"Руда":                  {"Ore", "Руда"},
	"Качество":              {"Quality", "Якість"},
	" м, точность ±":        {" m, accuracy ±", " м, точність ±"},
	"Исправить":             {"Edit", "Виправити"},
	"Сохранить":             {"Save", "Зберегти"},
	"Не число: ":            {"Not a number: ", "Не число: "},
	"Лететь сюда":           {"Fly here", "Летіти сюди"},
	"Вернуть на карту":      {"Return to the map", "Повернути на карту"},
	"Собрано":               {"Collected", "Зібрано"},
	"Описание":              {"Description", "Опис"},
	"Имя шарда ":            {"Name of shard ", "Ім’я шарда "},
	"Новых камней: ":        {"New rocks: ", "Нових каменів: "},
	"Очистить карту?":       {"Clear the map?", "Очистити карту?"},
	"Очистить":              {"Clear", "Очистити"},
	"Удалить карту?":        {"Delete the map?", "Видалити карту?"},
	"Место корабля":         {"The ship's place", "Місце корабля"},
	"Добавить депозит":      {"Add deposit", "Додати депозит"},
	"Координаты":            {"Coordinates", "Координати"},
	"Добавить":              {"Add", "Додати"},
	"Карта поверх игры":     {"Map over the game", "Карта поверх гри"},
	"Не показывать коридор": {"Hide the corridor", "Не показувати коридор"},
	"Язык системы":          {"System language", "Мова системи"},
	"Настройки":             {"Settings", "Налаштування"},
	"Язык":                  {"Language", "Мова"},
	"Что программа видит на экране": {"What the program sees on the screen", "Що програма бачить на екрані"},
	"Пока ничего":                   {"Nothing yet", "Поки нічого"},
	"Версия ":                       {"Version ", "Версія "},
	" · Alt+ Insert проложить маршрут или снять выбор, Ж и Э листать депозиты, PageUp база здесь, Delete депозит добыт, End карта, Home лететь на базу, Shift+R сбросить маршрут": {" · Alt+ Insert plot a route or clear the choice, ; and ' leaf through deposits, PageUp base here, Delete deposit mined, End map, Home fly to the base, Shift+R clear the route", " · Alt+ Insert прокласти маршрут або зняти вибір, Ж і Є гортати депозити, PageUp база тут, Delete депозит видобуто, End карта, Home летіти на базу, Shift+R скинути маршрут"},
	"Следующий депозит":          {"Next deposit", "Наступний депозит"},
	"Rock Navigator не запущен":  {"Rock Navigator is not running", "Rock Navigator не запущено"},
	"не удалось открыть окно":    {"could not open the window", "не вдалося відкрити вікно"},
	"Star Citizen не запущен":    {"Star Citizen is not running", "Star Citizen не запущено"},
	"Окно игры не видно":         {"The game's window is not visible", "Вікно гри не видно"},
	"Игра не на переднем плане":  {"The game is not in front", "Гра не на передньому плані"},
	"Камни не читаются: ":        {"Rocks cannot be read: ", "Камені не читаються: "},
	"Нет доступа к экрану: ":     {"No access to the screen: ", "Немає доступу до екрана: "},
	"Маршрут через все депозиты": {"Route through all deposits", "Маршрут через усі депозити"},
	"Не могу открыть базу камней. Программа ничего в ней не меняла.": {"Cannot open the rock base. The program changed nothing in it.", "Не можу відкрити базу каменів. Програма нічого в ній не змінювала."},
	"Не могу открыть окно программы: ":                               {"Cannot open the program's window: ", "Не можу відкрити вікно програми: "},
	"Открыть":          {"Open", "Відкрити"},
	"Коридор движения": {"Flight corridor", "Коридор руху"},
	"Звуки":            {"Sounds", "Звуки"},
	"Выход":            {"Exit", "Вихід"},
	"неверный запрос":  {"wrong request", "неправильний запит"},
	"размер карты: от 100 до 1000000 км": {"map size: from 100 to 1000000 km", "розмір карти: від 100 до 1000000 км"},
	"Размер карты, км":                   {"Map size, km", "Розмір карти, км"},
	"Разведан":                           {"Known", "Розвідано"},
	"Все ресурсы":                        {"All resources", "Усі ресурси"},
	"Поиск":                              {"Search", "Пошук"},
	"Найдено ":                           {"Found ", "Знайдено "},
	"Ничего не найдено":                  {"Nothing found", "Нічого не знайдено"},
}
