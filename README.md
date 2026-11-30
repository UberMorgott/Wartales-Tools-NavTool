# navtool — дороги сквозь города на карте мира Wartales

Армия на карте мира ходит только по `assets/worldmap/collides/navmesh.dat` (навмеш из выпуклых ячеек). Каждый город в нём — «дыра», поэтому армия обходит город. `navtool` добавляет в навмеш проходимые ячейки-«мосты» через город. Файлы `.prefab` города не трогаются.

| Ванильный навмеш | С мостом (`navtool png ... example-spec.txt`) |
|---|---|
| ![до](docs/cortia-before.png) | ![после](docs/cortia-after.png) |

В игре (Кортия): ваниль — армия обходит город, с мостом — идёт насквозь.

![ваниль](docs/cortia-ingame-before.gif) ![мост](docs/cortia-ingame-after.gif)

## Команды

```
navtool holes <navmesh.dat> [x y радиус]              список дыр (города, скалы, озёра): центр, площадь, размер
navtool png   <navmesh.dat> <x> <y> <радиус> <out.png> [spec.txt]   картинка области; со spec новые ячейки зелёные
navtool apply <ванильный navmesh.dat> <spec.txt> <новый navmesh.dat>
```

`spec.txt` — по команде на строку, `#` — комментарий. Команда одна:
`bridge x1 y1 x2 y2` — ячейка от края города, ближайшего к точке 1, до края, ближайшего к точке 2 (одна прямая дорога: вход → выход). Пример: [example-spec.txt](example-spec.txt).

## Пошагово

1. **Ванильный файл.** Достаньте quickbms из `assets.pak` файл `assets/worldmap/collides/navmesh.dat` (как и другие файлы). Всегда работайте от *ванильного* файла.
2. **Найдите город.** Координаты всех городов: [docs/towns.md](docs/towns.md). Или: `x`/`y` города в `content/regions/<Регион>/POI/Region*.prefab`, затем `navtool holes navmesh.dat <x> <y> 40` — покажет дыру города.
3. **Картинка.** `navtool png navmesh.dat 1597 2203 45 town.png` — светлое = проходимо, тёмное = дыры, синяя сетка подписана координатами (x растёт вправо, y растёт вниз, как на карте мира).
4. **Spec.** Выберите две точки на краю тёмной дыры, где дорога входит и выходит (до края ≤ 10 единиц), запишите `bridge x1 y1 x2 y2`.
5. **Проверка.** `navtool png navmesh.dat 1597 2203 45 check.png spec.txt` — мост зелёный.
6. **Сборка.** `navtool apply navmesh.dat spec.txt navmesh.new` → `line 1: new cell 184806 joins cells 95516 and 99895`.
7. **Импорт.** Верните `navmesh.new` под именем `navmesh.dat` в `assets.pak` через quickbms. Новый файл больше ванильного (+68 байт на мост) — нужен `reimport2`.
8. **В игре.** Приказ идти на другую сторону города — армия идёт прямо через мост, в город не заходит и не останавливается. Зайти в город по клику можно как раньше.

![Стромкапп](docs/stromkapp-after.png)

## Правила (navtool проверяет сам и пишет, что не так)

- Мост соединяет два разных края одной дыры; ячейка должна быть выпуклой и целиком лежать в дыре (не налезать на проходимую землю и не пересекать чужие рёбра). Иначе — ошибка с номером строки spec, файл не пишется.
- Несколько мостов в одном городе можно: следующий может начинаться от бокового края предыдущего (развилка/изгиб). Пересекаться мосты не могут.
- Номера новых ячеек = максимальный номер в файле + 1. Применяйте spec только к ванильному файлу: повторный прогон по уже изменённому файлу будет отклонён.
- `water_navmesh.dat` (вода) не меняется.

## Нужно ли менять .prefab города?

Нет. Проходимость берётся только из `navmesh.dat`: игра загружает его при каждой загрузке мира. Правка `Collide` в `.prefab` проходимость не меняет — навмеш пересобирается, только если меняется хэш рельефа (16 байт в начале файла), а он от городов не зависит; принудительная пересборка вешает игру. `navtool` эти 16 байт не трогает.

## После обновления игры

- Формат файла — сериализатор библиотеки движка (`shiro.navmesh.Serializer`), а не данные игры; игра грузит его из `assets.pak` по пути `assets/worldmap/collides/navmesh.dat`. Если формат когда-нибудь изменится, `navtool` откажется читать файл, а не испортит его.
- Если обновление поменяло `navmesh.dat` (новые регионы, правки карты): снова достаньте *новый* ванильный файл и прогоните тот же spec. Spec задан координатами, а не номерами ячеек, поэтому переживает перенумерацию и новые ячейки.
- Если у города изменился контур, мост либо привяжется к новым краям, либо `apply` откажет с понятной ошибкой — поправьте точки по новой картинке `png`.
- Новые регионы: проверьте их города по `holes`/`png` (у некоторых городов нет отдельной дыры — см. пустые строки в [docs/towns.md](docs/towns.md)).

## Как распространять мод

- Игрокам не нужен весь `assets.pak` (11 ГБ). Выкладывайте только собранный `navmesh.dat` (~4 МБ) и `.bat` с quickbms, который импортирует его в *их* `assets.pak` (`reimport2`, т.к. файл больше оригинала) — как у WR Visuals.
- Проверка файлов в Steam или обновление игры возвращает ванильный файл — игрок просто запускает `.bat` снова.
- Если обновление изменило `navmesh.dat`, сначала пересоберите файл из нового ванильного и выложите его. Старый файл поверх новой игры затрёт новые данные карты.
- В кооперативе ставьте файл всем игрокам.

## Проверено (Wartales 1.0.48274)

- Чтение/запись ванильного файла байт-в-байт (`go test`, переменная `NAVMESH` = путь к файлу).
- `navmesh.dat` с `example-spec.txt`, вставленный в `assets.pak` (новые данные дописаны в конец, запись указывает на них — то же, что делает `reimport2`): армия проходит насквозь Кортию (T2, запад → восток) и Стромкапп (T1, север → юг); в город не заходит.
- Сам `.bat`/quickbms `reimport2` здесь не проверялся — это ваш рабочий процесс.

## Редактирование регионов: поля, виноградники и корабли (`v1.1.0`)

Начиная с `v1.1.0`, `navtool` умеет менять саму карту мира (добавлять пшеничные поля, динамически подменять массивы `meshSpray` вроде виноградников и запускать декоративные плавающие корабли в любом море/озере) **целиком через `res2.pak` (или `res1.pak`)**, без правки `content.pak`, `assets.pak` и `hlboot.dat`.

### Что получается в игре (проверено в Wartales 1.0.48274)

**1. Пшеничные поля у мельницы Вертруза + замена всех 5 835 сухих лоз на зелёные виноградники:**

| Ваниль (сухие лозы, полей нет) | С `res2.pak` (`example-vertruse-spec.txt`) |
|---|---|
| ![до](docs/vertruse-before.png) | ![после](docs/vertruse-after.png) |

Если скрыть новый слой зелёных лоз, под ним остаётся чистая земля — все 5 835 ванильных `dead_vines` скрыты полностью (без правки `content.pak`):

![проверка скрытия сухих лоз](docs/vertruse-dead-hidden.png)

**2. Плавающие корабли вне Белериона (залив на юге Тилтрена):**

| Ваниль (пустой залив) | С `res2.pak` (`example-tiltren-spec.txt`) |
|---|---|
| ![до](docs/tiltren-ships-before.png) | ![после](docs/tiltren-ships.gif) |

---

### Новые команды

```
navtool pak-extract <in.pak> <путь/внутри> <out>     достать один файл из любого Heaps .pak (включая 9 ГБ content.pak)
navtool pak-build   <out.pak> <папка>                собрать Heaps PAK v0 (например, res2.pak)
navtool prefab-json <in.prefab> <out.json>           распаковать HBSON .prefab/.l3d в читаемый UTF-8 JSON
navtool spray-info  <content.dat> [splitSize]        показать кол-во инстансов, границы XY/Z и splitID файла meshSpray
navtool world       <in.prefab> <spec.txt> <out.prefab> [out-dat-dir]
                                                     применить world-spec к Region*.prefab (на входе HBSON или JSON)
```

> [!NOTE]
> Движок Wartales читает `.prefab` и `.l3d` и в бинарном HBSON, и в обычном UTF-8 JSON. Поэтому `navtool prefab-json` и `navtool world` сразу выдают читаемый JSON, который можно открывать и править в любом текстовом редакторе.

---

### Формат `world-spec.txt` (`#` — комментарий)

#### 1. Поля (`field`)
```
field <x> <y> <z> <size> <rotZ> [variant]
```
Добавляет наземную декаль поля (`advancedDecal`, `renderMode: "Terrain"` — сама ложится по рельефу, навмеш не ломает, тени динамические).
- `x y z` — мировые координаты (для `z` достаточно высоты примерно рядом с землёй, глубина проекции `50`).
- `size` — размер поля (обычно `40`–`60`), `rotZ` — поворот в градусах (`0`–`360`).
- `variant`: `wheat` (золотая пшеница, как в Тилтрене), `wheat2`, `green`, `green2` (зелёные поля Артеса), `vines`, `vines2` (грядки виноградников).

#### 2. Замена `meshSpray` — виноградники и растительность (`spray-clone` + `hide-spray`)
```
spray-clone <имя> <исходный.dat> <split> <model1,model2,...> [условие_видимости]
hide-spray  <имя_ванильного> <split> <исходный.dat> <stem1,stem2,...> [условие_видимости]
```
- **`spray-clone`** берёт 30-байтный бинарный `content.dat` (например, `dead_vines/content.dat` из `content.pak` — там уже лежат точные мировые `x, y, z` всех 5 835 кустов Вертруза), клонирует его в `<out-dat-dir>/<имя>/content.dat` с равномерным распределением новых моделей (`vines02.FBX,vines03.FBX`), добавляет в префаб узел `meshSpray` с `dynamicObject: true` и (если задано условие) прописывает `setObjectVisible` в `SettingManager.onInit()`.
- **`hide-spray`** по исходному `content.dat` вычисляет точные имена всех `QuadTree`-батчей ванильного `meshSpray` (`<имя>_<stem>_{splitID}`) и прописывает их скрытие/переключение в `SettingManager.onInit()`.
- **Как привязать к сюжету (до/после мора в Вертрузе):**
  - В примере [example-vertruse-spec.txt](example-vertruse-spec.txt) переданы `!globals.vertruseBlight` (для зелёных) и `globals.vertruseBlight` (для сухих).
  - Пока сюжетный флаг `globals.vertruseBlight` не выставлен — видны только зелёные виноградники. Как только в диалоге/квесте скрипт выполнит `globals.vertruseBlight = true;` (и вызовет `setObjectVisible` или перезайдёт в карту) — зелёные скроются, а сухие появятся.
  - Если нужна постоянная замена без сюжета — укажите `true` для `spray-clone` и `false` (или ничего) для `hide-spray`.
  - Важный нюанс движка: `setObjectVisible` трактует `null` как `true`, поэтому `navtool` автоматически оборачивает выражения вида `globals.foo` в `(globals.foo) == true`.

#### 3. Плавающие корабли в любом море/озере (`ship`)
```
ship <имя> <модель> <скорость> <z> <x1> <y1> <x2> <y2> [x3 y3 ...]
```
Добавляет декоративный корабль, бесконечно плавающий по замкнутой гладкой петле (Catmull-Rom) носом по курсу. Работает в **любом** регионе, без правки `hlboot.dat`, водного навмеша и флага `WaterRegion`.
- `модель`: `merchant` (трёхмачтовый торговый), `irhien` (ирхиенский с косыми парусами), `pirate` (пиратский), `legion` (легионский) — либо путь к своему `.prefab`.
- `скорость`: мировых единиц в секунду (`8`–`14` выглядит естественно).
- `z`: высота уровня воды (для океана в южных/западных регионах `z = 0`).
- `x1 y1 x2 y2 ...`: минимум 2 точки маршрута (лучше 4–6 точек по овалу/восьмёрке в открытой воде).

> [!IMPORTANT]
> Это **декоративные** корабли (без столкновений, абордажа, динамической качки и кильватерного следа). Полноценные интерактивные NPC-корабли (`ent.Roaming`) привязаны к `Belerion_1` хардкодом в `hlboot.dat` (`ent.Roaming.init`), поэтому их нельзя выпустить в другие регионы без патча байткода.

---

### Пошаговая сборка `res2.pak` (пример)

Готовые примеры лежат в репозитории: [example-vertruse-spec.txt](example-vertruse-spec.txt) и [example-tiltren-spec.txt](example-tiltren-spec.txt).

1. **Достаньте исходные файлы из паков игры.** Если ставите поверх Wartales Remastered (`res1.pak`), берите `Region.prefab` Тилтрена именно из `res1.pak`, чтобы не потерять правки WR (а `RegionGosenberg1.prefab` в `res1.pak` не меняется, он берётся из `res.pak`):

```powershell
navtool pak-extract "D:\Steam\steamapps\common\Wartales\res.pak"     content/regions/Gosenberg_1/POI/RegionGosenberg1.prefab RegionGosenberg1.prefab
navtool pak-extract "D:\Steam\steamapps\common\Wartales\res1.pak"    content/regions/Alazar_Aneding/POI/Region.prefab        Region.prefab
navtool pak-extract "D:\Steam\steamapps\common\Wartales\content.pak" prefabs/lighting/worldmap.dat/dead_vines/content.dat    dead_vines.dat
```

2. **Примените spec-файлы в чистую папку `pakroot`** (сохраняя точные пути внутри пака):

```powershell
navtool world RegionGosenberg1.prefab example-vertruse-spec.txt `
  pakroot/content/regions/Gosenberg_1/POI/RegionGosenberg1.prefab `
  pakroot/content/regions/Gosenberg_1/POI/RegionGosenberg1.dat

navtool world Region.prefab example-tiltren-spec.txt `
  pakroot/content/regions/Alazar_Aneding/POI/Region.prefab
```

3. **Соберите `res2.pak` и положите в папку игры рядом с `res1.pak`:**

```powershell
navtool pak-build res2.pak pakroot
```

4. **Как встроить в свой `res1.pak`:** просто перенесите получившиеся файлы из `pakroot/content/...` в дерево вашего `res1.pak` (отдельный `res2.pak` нужен только для быстрого теста без пересборки основного мода). Порядок загрузки паков в игре: `res.pak → res1.pak → res2.pak → assets.pak → content.pak → map.pak`, поэтому всё под `content/` из `res1.pak`/`res2.pak` перекрывает `res.pak`.

5. **Как подобрать координаты:**
   - Города и ориентиры — в [docs/towns.md](docs/towns.md) и через `navtool prefab-json` по `Region*.prefab`.
   - Контуры берегов, дорог и препятствий — через `navtool png navmesh.dat <x> <y> <радиус> map.png` (та же система мировых XY).
   - Проверить границы любого ванильного `meshSpray` — `navtool spray-info dead_vines.dat 128`.

Сборка из исходников: Go 1.22+, `go build`.
