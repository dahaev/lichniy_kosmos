package mock

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
)

// Word budget: optional paragraphs are added until the text reaches
// targetWords and removed again if it passes ceilingWords.
const (
	targetWords  = 2150
	ceilingWords = 2600
)

type chartBody struct {
	ID            string   `json:"id"`
	Sign          string   `json:"sign"`
	PossibleSigns []string `json:"possible_signs"`
	Retrograde    *bool    `json:"retrograde"`
	Longitude     float64  `json:"reference_longitude"`
}

type chartAspect struct {
	A    string `json:"a"`
	B    string `json:"b"`
	Kind string `json:"kind"`
}

type chartWarning struct {
	Code string `json:"code"`
	Body string `json:"body"`
}

type chartFacts struct {
	Mode    string        `json:"mode"`
	Bodies  []chartBody   `json:"bodies"`
	Aspects []chartAspect `json:"aspects"`
	Houses  []struct {
		Number    int     `json:"number"`
		Longitude float64 `json:"longitude"`
	} `json:"houses"`
	Angles   map[string]float64 `json:"angles"`
	Warnings []chartWarning     `json:"warnings"`
}

func (c chartFacts) body(id string) (chartBody, bool) {
	for _, b := range c.Bodies {
		if b.ID == id {
			return b, true
		}
	}
	return chartBody{}, false
}

func (c chartFacts) known() bool { return c.Mode == "known" && len(c.Houses) == 12 && c.Angles != nil }

// house returns the house a body falls into (known charts only).
func (c chartFacts) house(lon float64) int {
	for i := range 12 {
		from := c.Houses[i].Longitude
		to := c.Houses[(i+1)%12].Longitude
		span := math.Mod(to-from+360, 360)
		if math.Mod(lon-from+360, 360) < span {
			return c.Houses[i].Number
		}
	}
	return 1
}

func signAt(lon float64) sign {
	return signs[int(math.Mod(lon+360, 360)/30)%12]
}

// para is a paragraph with the indicators it relies on.
type para struct {
	text     string
	refs     []string
	optional bool
}

type composer struct {
	c     chartFacts
	r     *rand.Rand
	known map[string]bool
	// used aspects are told once per reading.
	used map[string]bool
}

func (k *composer) pick(list []string) string { return list[k.r.IntN(len(list))] }

func (k *composer) sign(id string) sign {
	b, _ := k.c.body(id)
	return signByID[b.Sign]
}

// compose builds the full reading document from the chart facts.
func compose(facts json.RawMessage, short bool) (generation.ReadingDocument, error) {
	var c chartFacts
	if err := json.Unmarshal(facts, &c); err != nil {
		return generation.ReadingDocument{}, fmt.Errorf("mock: chart facts: %w", err)
	}
	for _, id := range []string{"sun", "moon", "mercury", "venus", "mars", "jupiter", "saturn"} {
		b, ok := c.body(id)
		if _, known := signByID[b.Sign]; !ok || !known {
			return generation.ReadingDocument{}, fmt.Errorf("mock: chart has no sign for %s", id)
		}
	}
	known, err := generation.Indicators(facts)
	if err != nil {
		return generation.ReadingDocument{}, err
	}
	sum := sha256.Sum256(facts)
	k := &composer{c: c, known: known, used: map[string]bool{},
		r: rand.New(rand.NewPCG(binary.LittleEndian.Uint64(sum[:8]), binary.LittleEndian.Uint64(sum[8:16])))} //nolint:gosec // phrasing variety, not security

	sections := [][]para{
		k.overview(), k.character(), k.emotions(), k.communication(),
		k.relationships(), k.work(), k.challenges(), k.integration(),
	}
	doc := generation.ReadingDocument{
		SchemaVersion: generation.ReadingSchemaVersion,
		Summary:       k.summary(),
		Questions:     k.questions(),
		VisualConcept: k.visualConcept(),
		Symbols:       k.symbols(),
	}
	include := budget(sections, doc, short)
	for i, key := range generation.SectionKeys {
		var texts []string
		refs := []string{}
		for j, p := range sections[i] {
			if !include[i][j] {
				continue
			}
			texts = append(texts, p.text)
			for _, ref := range p.refs {
				if k.known[ref] && !slices.Contains(refs, ref) {
					refs = append(refs, ref)
				}
			}
		}
		doc.Sections = append(doc.Sections, generation.ReadingSection{
			Key: key, Title: titles[key], Text: strings.Join(texts, "\n\n"), Refs: refs,
		})
	}
	return doc, nil
}

var titles = map[string]string{
	"overview":      "Общий рисунок",
	"character":     "Характер",
	"emotions":      "Чувства",
	"communication": "Мысль и речь",
	"relationships": "Близость",
	"work":          "Дело",
	"challenges":    "Напряжения",
	"integration":   "Целое",
}

// budget decides which paragraphs go into the text: all mandatory ones,
// then optional ones round-robin until the target is reached. A short
// document (MockProvider scenario) keeps only the first paragraph of each
// chapter.
func budget(sections [][]para, doc generation.ReadingDocument, short bool) [][]bool {
	include := make([][]bool, len(sections))
	total := generation.CountWords(doc.Summary)
	for _, q := range doc.Questions {
		total += generation.CountWords(q)
	}
	for i, ps := range sections {
		include[i] = make([]bool, len(ps))
		total += generation.CountWords(titles[generation.SectionKeys[i]])
		for j, p := range ps {
			if short {
				include[i][j] = j == 0
			} else {
				include[i][j] = !p.optional
			}
			if include[i][j] {
				total += generation.CountWords(p.text)
			}
		}
	}
	if short {
		return include
	}
	for added := true; added && total < targetWords; {
		added = false
		for i, ps := range sections {
			for j, p := range ps {
				if p.optional && !include[i][j] {
					include[i][j] = true
					total += generation.CountWords(p.text)
					added = true
					break
				}
			}
			if total >= targetWords {
				break
			}
		}
	}
	for i := len(sections) - 1; i >= 0 && total > ceilingWords; i-- {
		for j := len(sections[i]) - 1; j >= 0 && total > ceilingWords; j-- {
			if sections[i][j].optional && include[i][j] {
				include[i][j] = false
				total -= generation.CountWords(sections[i][j].text)
			}
		}
	}
	return include
}

func (k *composer) aspectsOf(id string, kinds ...string) []chartAspect {
	var out []chartAspect
	for _, a := range k.c.Aspects {
		if (a.A == id || a.B == id) && (len(kinds) == 0 || slices.Contains(kinds, a.Kind)) {
			out = append(out, a)
		}
	}
	return out
}

func (k *composer) aspectPara(a chartAspect, optional bool) para {
	pa, pb := planetByID[a.A], planetByID[a.B]
	text := fmt.Sprintf(k.pick(aspectTemplates[a.Kind]), pa.gen, pb.gen, pa.theme, pb.theme, pa.nom, pb.nom)
	return para{text: text, refs: []string{generation.AspectRef(a.A, a.B, a.Kind), a.A, a.B}, optional: optional}
}

// aspects returns up to n aspect paragraphs of a body, skipping those
// already used; the first is mandatory.
func (k *composer) aspects(id string, n int) []para {
	var out []para
	for _, a := range k.aspectsOf(id) {
		ref := generation.AspectRef(a.A, a.B, a.Kind)
		if k.used[ref] || len(out) == n {
			continue
		}
		k.used[ref] = true
		out = append(out, k.aspectPara(a, len(out) > 0))
	}
	return out
}

func (k *composer) nuancePara(id string) para {
	s := k.sign(id)
	return para{text: fmt.Sprintf(k.pick(nuance[id]), s.loc, s.tone, s.gift, s.shadow, s.need), refs: []string{id}}
}

func (k *composer) elementPara(id string) para {
	return para{text: planetElement[id][k.sign(id).element], refs: []string{id}}
}

func (k *composer) housePara(id string, optional bool) []para {
	if !k.c.known() {
		return nil
	}
	b, _ := k.c.body(id)
	h := k.c.house(b.Longitude)
	p := planetByID[id]
	text := fmt.Sprintf(k.pick([]string{
		"В карте с точным временем видно и то, где разворачивается эта тема: %[1]s находится в %[2]d-м доме, а это сфера, в которой важны %[3]s. Именно здесь качества %[4]s проявляются заметнее всего и чаще всего требуют твоего участия.",
		"Дом показывает сцену, на которой играет планета. %[1]s стоит в %[2]d-м доме — в сфере, где важны %[3]s. Значит, всё сказанное выше чаще всего оживает именно там, и туда стоит смотреть, когда хочется понять себя лучше.",
		"%[1]s в %[2]d-м доме переносит эти качества в конкретную область жизни: здесь важны %[3]s. В этой сфере тема %[4]s звучит громче всего — и радует, и требует внимания чаще, чем в других.",
	}), p.nom, h, houseMeaning[h], p.gen)
	return []para{{text: text, refs: []string{id, fmt.Sprintf("house:%d", h)}, optional: optional}}
}

// weights: how much each body contributes to the element and modality balance.
var weights = map[string]float64{
	"sun": 3, "moon": 3, "mercury": 2, "venus": 2, "mars": 2, "jupiter": 1, "saturn": 1, "uranus": 0.5, "neptune": 0.5, "pluto": 0.5,
}

func (k *composer) balance() (dominant, weak element, mode modality) {
	var el [4]float64
	var md [3]float64
	for _, b := range k.c.Bodies {
		s, ok := signByID[b.Sign]
		if !ok {
			continue
		}
		el[s.element] += weights[b.ID]
		md[s.modality] += weights[b.ID]
	}
	if k.c.known() {
		asc := signAt(k.c.Angles["asc"])
		el[asc.element] += 2
		md[asc.modality] += 2
	}
	for e := range el {
		if el[e] > el[dominant] {
			dominant = element(e)
		}
		if el[e] < el[weak] {
			weak = element(e)
		}
	}
	for m := range md {
		if md[m] > md[mode] {
			mode = modality(m)
		}
	}
	return dominant, weak, mode
}

func (k *composer) overview() []para {
	sun, moon := k.sign("sun"), k.sign("moon")
	dominant, _, mode := k.balance()
	out := []para{{refs: []string{"sun", "moon"}, text: k.pick([]string{
		"Натальная карта — это снимок неба в момент рождения. Она не предсказывает событий и не ставит диагнозов: это скорее карта местности, на которой отмечены естественные склонности, сильные стороны и участки, где дорога идёт в гору. Разбор ниже собран из того, что действительно рассчитано для этой карты, — положений десяти тел, их знаков и связей между ними.",
		"Эта карта — портрет неба в момент твоего рождения. Читать её стоит не как приговор и не как прогноз, а как разговор о том, что дано тебе от природы и какие качества просят развития. Всё, о чём пойдёт речь дальше, опирается на рассчитанные положения тел и аспекты между ними.",
	})}}

	trio := fmt.Sprintf("Главная тройка карты — Солнце %s, Луна %s", sun.loc, moon.loc)
	refs := []string{"sun", "moon"}
	if k.c.known() {
		asc := signAt(k.c.Angles["asc"])
		trio += fmt.Sprintf(" и асцендент в знаке %s", asc.gen)
		refs = append(refs, "angle:asc")
	}
	trio += fmt.Sprintf(". Солнце показывает, куда направлена воля и что даёт ощущение смысла: здесь это %s. Луна говорит о внутреннем мире и о том, что дарит покой: здесь чувства окрашены %s. ", sun.gift, moon.tone)
	if sun.element == moon.element {
		trio += fmt.Sprintf("Оба светила находятся в знаках одной стихии — %s, поэтому желания и чувства обычно не спорят друг с другом, а характер ощущается цельным.", elementNames[sun.element])
	} else {
		trio += fmt.Sprintf("Светила стоят в разных стихиях — %s и %s, поэтому внутри живут две разные мелодии: то, чего хочется, и то, что успокаивает, не всегда совпадают. Это не недостаток, а источник глубины.", elementNames[sun.element], elementNames[moon.element])
	}
	out = append(out,
		para{text: trio, refs: refs},
		para{text: elementDominant[dominant], refs: []string{"sun", "moon"}},
		para{text: modalityDominant[mode], refs: []string{"sun", "moon"}, optional: true},
		para{text: k.modeNote(), refs: []string{"moon"}},
		para{optional: true, refs: []string{"uranus", "neptune", "pluto"}, text: fmt.Sprintf(
			"Уран %s, Нептун %s и Плутон %s — медленные планеты: они годами остаются в одном знаке и описывают скорее поколение, чем отдельного человека. Через них ты разделяешь со сверстниками общий фон — то, о чём мечтает время, чего оно боится и что стремится изменить. Личными эти темы становятся тогда, когда медленные планеты связаны аспектами с Солнцем, Луной или ближайшими к ним телами.",
			k.sign("uranus").loc, k.sign("neptune").loc, k.sign("pluto").loc)},
	)
	return out
}

func (k *composer) modeNote() string {
	switch {
	case k.c.known():
		return "Время рождения известно точно, поэтому в разборе есть дома и оси карты: асцендент, середина неба, десцендент и основание неба. Они показывают, в каких сферах жизни проявляются качества тел и как тебя видят окружающие."
	case k.c.Mode == "range":
		return "Время рождения известно приблизительно. Положения тел за этот интервал почти не меняются, а вот дома и асцендент смещаются быстро, поэтому они в разборе не используются: лучше честно промолчать, чем придумать то, чего нельзя рассчитать. Если позже удастся уточнить время, карта станет подробнее."
	default:
		return "Время рождения неизвестно, поэтому карта построена на весь день рождения. Положения большинства тел за сутки меняются мало и читаются уверенно, а дома и асцендент без времени рассчитать нельзя — их в разборе нет. Луна движется быстрее всех, и там, где её положение неоднозначно, об этом сказано прямо."
	}
}

func (k *composer) character() []para {
	sun := k.sign("sun")
	out := []para{k.elementPara("sun"), k.nuancePara("sun")}
	out = append(out, k.housePara("sun", false)...)
	if k.c.known() {
		asc := signAt(k.c.Angles["asc"])
		out = append(out, para{
			text: ascElement[asc.element] + fmt.Sprintf(" Асцендент в знаке %s добавляет облику оттенок, окрашенный %s, и подсказывает, что в новой обстановке тебе помогает %s.", asc.gen, asc.tone, asc.gift),
			refs: []string{"angle:asc"},
		})
	}
	out = append(out, k.aspects("sun", 2)...)
	out = append(out, para{optional: true, refs: []string{"sun"}, text: fmt.Sprintf(
		"У каждой сильной стороны есть цена. Для Солнца %s это %s. Не стоит воевать с этой чертой: она часть той же природы, которая даёт силу. Достаточно замечать момент, когда она начинает управлять тобой, и мягко возвращать себе выбор. Здесь помогает простое правило — сначала пауза, потом решение.",
		sun.loc, sun.shadow)})
	out = append(out, para{optional: true, refs: []string{"sun"}, text: fmt.Sprintf(
		"Солнце со временем раскрывается всё полнее. В юности можно лишь смутно чувствовать свою природу, но с опытом всё яснее становится, что %s — не случайная черта, а настоящая опора. Чем увереннее ты опираешься на неё, тем легче даются решения и тем меньше энергии уходит на то, чтобы соответствовать чужим ожиданиям.", sun.gift)})
	return out
}

func (k *composer) emotions() []para {
	out := []para{k.elementPara("moon"), k.nuancePara("moon")}
	moon, _ := k.c.body("moon")
	if len(moon.PossibleSigns) > 1 {
		var names []string
		for _, id := range moon.PossibleSigns {
			names = append(names, signByID[id].nom)
		}
		other := signByID[moon.PossibleSigns[0]]
		if other.id == moon.Sign {
			other = signByID[moon.PossibleSigns[len(moon.PossibleSigns)-1]]
		}
		out = append(out, para{refs: []string{"moon"}, text: fmt.Sprintf(
			"Важная оговорка: за известный интервал времени Луна могла находиться в одном из знаков — %s. Выше она прочитана по опорному положению, но если тебе ближе описание знака %s, это вполне может быть правдой: тогда в чувствах сильнее звучит %s, а для равновесия нужнее %s.",
			strings.Join(names, " или "), other.gen, other.gift, other.need)})
	}
	sunSign, moonSign := k.sign("sun"), k.sign("moon")
	out = append(out, para{optional: true, refs: []string{"sun", "moon"}, text: fmt.Sprintf(
		"Солнце и Луна — это как внешний и внутренний голос. Солнце %s хочет, чтобы в жизни было место для того, что зажигает, а Луне %s для покоя нужно своё: %s. Когда эти потребности учтены обе, появляется ощущение дома внутри себя, и тогда внешние бури переживаются заметно легче.",
		sunSign.loc, moonSign.loc, moonSign.need)})
	out = append(out, k.housePara("moon", true)...)
	out = append(out, k.aspects("moon", 2)...)
	out = append(out, para{optional: true, refs: []string{"moon"}, text: k.pick([]string{
		"Луна описывает не только эмоции, но и привычки — то, что мы делаем автоматически, когда устали или растеряны. Полезно знать свои лунные способы утешения и выбирать среди них самые бережные: те, после которых становится легче, а не стыдно. Забота о себе в этом смысле — не роскошь, а навык, который можно тренировать.",
		"Чувства не требуют оправданий. Полезно иногда остановиться и спросить себя, что происходит внутри прямо сейчас, без попытки сразу исправить или объяснить. Луна лучше всего работает, когда её слышат: тогда интуиция становится союзником, а настроение перестаёт быть погодой, которая просто случается.",
	})})
	return out
}

func (k *composer) communication() []para {
	out := []para{k.elementPara("mercury"), k.nuancePara("mercury")}
	if b, _ := k.c.body("mercury"); b.Retrograde != nil && *b.Retrograde {
		out = append(out, para{refs: []string{"mercury"}, text: "В момент рождения Меркурий двигался попятно. Такой Меркурий часто думает не по прямой: возвращается к старым мыслям, пересматривает выводы, лучше понимает задним числом. Это не помеха, а особый стиль — склонность к рефлексии, редактированию и глубокому, а не быстрому пониманию."})
	}
	sun, mercury := k.sign("sun"), k.sign("mercury")
	if sun.id == mercury.id {
		out = append(out, para{optional: true, refs: []string{"sun", "mercury"}, text: fmt.Sprintf("Меркурий находится в одном знаке с Солнцем, поэтому мысль и воля говорят одним голосом. Мысль и поступки окрашены одним и тем же — %s. Иногда это мешает увидеть ситуацию чужими глазами, и тогда полезен собеседник другого склада.", sun.tone)})
	} else {
		out = append(out, para{optional: true, refs: []string{"sun", "mercury"}, text: fmt.Sprintf("Меркурий стоит в знаке %s, а Солнце — в знаке %s. Получается, что манера думать немного отличается от того, как ты действуешь и чувствуешь себя: в мыслях больше одного, в поступках — другого. Это даёт уму гибкость и умение посмотреть на себя со стороны.", mercury.gen, sun.gen)})
	}
	out = append(out, k.aspects("mercury", 2)...)
	out = append(out, para{optional: true, refs: []string{"mercury"}, text: fmt.Sprintf(
		"В споре и в переписке особенно заметна тень этого Меркурия — %s. Помогает простая привычка: прежде чем ответить на важное сообщение, перечитать его ещё раз и спросить себя, что собеседник на самом деле хотел сказать. Слова, сказанные вовремя и к месту, делают для тебя больше, чем самые точные аргументы.",
		mercury.shadow)})
	out = append(out, para{optional: true, refs: []string{"mercury"}, text: "Меркурий отвечает и за то, как ты учишься. Лучше всего знания укладываются тогда, когда формат совпадает с природой ума: кому-то нужен живой разговор, кому-то схема, кому-то практика или образ. Стоит присмотреться, после каких занятий новое остаётся надолго, и выбирать именно их."})
	return out
}

func (k *composer) relationships() []para {
	out := []para{k.elementPara("venus"), k.nuancePara("venus")}
	venus, mars := k.sign("venus"), k.sign("mars")
	text := fmt.Sprintf("Венера показывает, что тебя притягивает и как ты выражаешь нежность, а Марс — как ты добиваешься желаемого и проявляешь страсть. Здесь Венера %s, а Марс %s. ", venus.loc, mars.loc)
	if venus.element == mars.element {
		text += "Они стоят в знаках одной стихии, поэтому нежность и желание говорят на одном языке: то, что нравится, легко превращается в действие."
	} else {
		text += fmt.Sprintf("Стихии у них разные — %s и %s, — поэтому в любви может чувствоваться внутренний диалог между тем, что трогает, и тем, что зажигает. Партнёру полезно понимать обе стороны.", elementNames[venus.element], elementNames[mars.element])
	}
	out = append(out, para{text: text, refs: []string{"venus", "mars"}})
	if k.c.known() {
		dsc := signAt(k.c.Angles["dsc"])
		out = append(out, para{refs: []string{"angle:dsc"}, text: dscElement[dsc.element] + fmt.Sprintf(" Знак %s на десценденте говорит, что в партнёре тебя особенно трогает %s.", dsc.gen, dsc.gift)})
	}
	out = append(out, k.aspects("venus", 2)...)
	out = append(out, para{optional: true, refs: []string{"venus"}, text: fmt.Sprintf(
		"У Венеры %s есть и уязвимое место: %s. Это не повод отказываться от близости, а подсказка, о чём стоит говорить с партнёром заранее, пока всё спокойно. Чем раньше в отношениях появляется язык для таких разговоров, тем меньше обид копится молча и тем больше остаётся тепла.",
		venus.loc, venus.shadow)})
	out = append(out, para{optional: true, refs: []string{"venus"}, text: "Близость строится не только на совпадениях. Самые прочные связи часто возникают там, где двое умеют договариваться о различиях: о темпе, о свободе, о способах заботы. Карта показывает естественный стиль любви, но не определяет, с кем и как сложатся отношения, — это всегда совместное творчество."})
	return out
}

func (k *composer) work() []para {
	jupiter, saturn := k.sign("jupiter"), k.sign("saturn")
	out := []para{k.elementPara("mars"), k.nuancePara("mars"),
		{refs: []string{"jupiter"}, text: jupiterElement[jupiter.element] + fmt.Sprintf(" Юпитер %s добавляет к этому %s — качество, на которое стоит опираться, когда хочется расти.", jupiter.loc, jupiter.gift)},
		{refs: []string{"saturn"}, text: saturnElement[saturn.element] + fmt.Sprintf(" Сатурн %s напоминает: зрелость приходит через терпение, и главная опора здесь — %s.", saturn.loc, saturn.need)},
	}
	if k.c.known() {
		mc := signAt(k.c.Angles["mc"])
		out = append(out, para{refs: []string{"angle:mc"}, text: mcElement[mc.element] + fmt.Sprintf(" Знак %s на середине неба подсказывает, что в профессии тебя ведёт %s.", mc.gen, mc.gift)})
	}
	out = append(out, k.housePara("mars", true)...)
	out = append(out, para{optional: true, refs: []string{"jupiter", "saturn"}, text: fmt.Sprintf(
		"Юпитер и Сатурн работают в паре, как газ и тормоз. Юпитер %s зовёт расширяться и пробовать, Сатурн %s проверяет, выдержит ли конструкция. Если слушать только первого, легко взять на себя слишком много; если только второго — не решиться ни на что новое. Хорошие профессиональные решения рождаются там, где у обоих есть голос.",
		jupiter.loc, saturn.loc)})
	mars := k.sign("mars")
	out = append(out, para{optional: true, refs: []string{"mars"}, text: fmt.Sprintf(
		"Чтобы энергия Марса %s не уходила впустую, ей нужна подходящая среда. Здесь это %s. Если в работе этого нет совсем, мотивация постепенно гаснет, даже когда задача сама по себе интересна. Стоит прямо искать или создавать такие условия — это не каприз, а забота о собственном двигателе.",
		mars.loc, mars.need)})
	out = append(out, para{optional: true, refs: []string{"mars", "saturn"}, text: "Призвание редко бывает одной точкой. Чаще это направление, в котором ты раз за разом оказываешься, даже если формально меняешь занятия. Стоит заметить, какие задачи дают ощущение, что время пролетело незаметно, и какие результаты радуют спустя годы: в них и прячется ответ на вопрос о деле."})
	return out
}

func (k *composer) challenges() []para {
	var hard []chartAspect
	anyHard := false
	for _, a := range k.c.Aspects {
		if a.Kind != "square" && a.Kind != "opposition" {
			continue
		}
		anyHard = true
		if !k.used[generation.AspectRef(a.A, a.B, a.Kind)] {
			hard = append(hard, a)
		}
	}
	_, weak, _ := k.balance()
	saturn := k.sign("saturn")
	out := []para{{refs: []string{"saturn"}, text: fmt.Sprintf("В каждой карте есть места трения. Они не говорят о том, что с тобой что-то не так, — скорее показывают, где лежит самая плодотворная работа. Сатурн %s указывает на одну из таких тем: здесь может мешать %s. С годами именно это место часто становится источником зрелой силы.", saturn.loc, saturn.shadow)}}
	if anyHard && len(hard) == 0 {
		out = append(out, para{refs: []string{"saturn"}, text: "Напряжённые аспекты этой карты уже встретились в главах выше — там, где речь шла о характере, чувствах и близости. Стоит перечитать их подряд: часто это одна и та же тема, которая звучит в разных сферах жизни. Если её назвать, с ней становится легче обращаться, а энергия, которая уходила на внутренний спор, освобождается для дела."})
	}
	if !anyHard {
		out = append(out, para{refs: []string{"sun", "moon"}, text: "Напряжённых аспектов — квадратов и оппозиций — в карте нет. Это облегчает жизнь: внутренние силы скорее сотрудничают, чем спорят. Но у мягкой карты есть своя ловушка: без внешнего вызова легко остаться в зоне комфорта. Рост здесь чаще приходит не из кризиса, а из сознательно выбранной цели."})
	}
	for i, a := range hard {
		if i == 3 {
			break
		}
		out = append(out, k.aspectPara(a, i > 0))
	}
	out = append(out, para{text: elementWeak[weak], refs: []string{"sun", "moon"}})
	for _, w := range k.c.Warnings {
		if w.Code != "sign_boundary" {
			continue
		}
		p, ok := planetByID[w.Body]
		if !ok {
			continue
		}
		out = append(out, para{optional: true, refs: []string{w.Body}, text: fmt.Sprintf("%s находится у самой границы знаков, поэтому в характере могут смешиваться черты соседних знаков. Если описание %s в этом разборе кажется знакомым лишь отчасти, прислушайся к себе: возможно, тебе ближе соседний знак.", p.nom, p.gen)})
		break
	}
	out = append(out, para{optional: true, refs: []string{"saturn"}, text: "С напряжениями лучше работать не силой, а вниманием. Полезно замечать, в каких ситуациях одна и та же трудность возвращается снова и снова, и записывать, что тогда происходило. Со временем становится видна закономерность, а вместе с ней появляется и выбор: реагировать по-старому или попробовать новый ход. Каждая такая попытка, даже неудачная, укрепляет внутреннюю опору."})
	var retro []string
	for _, id := range []string{"jupiter", "saturn", "uranus", "neptune", "pluto"} {
		if b, _ := k.c.body(id); b.Retrograde != nil && *b.Retrograde {
			retro = append(retro, planetByID[id].nom)
		}
	}
	if len(retro) > 0 {
		out = append(out, para{optional: true, refs: []string{"saturn"}, text: fmt.Sprintf("Попятное движение в момент рождения было у таких тел: %s. Внешние планеты ретроградны значительную часть года, поэтому это не редкость, но их темы чаще проживаются внутри, чем выносятся наружу: сначала осмысление, потом действие.", strings.Join(retro, ", "))})
	}
	return out
}

func (k *composer) integration() []para {
	sun, moon, venus, mars := k.sign("sun"), k.sign("moon"), k.sign("venus"), k.sign("mars")
	dominant, weak, _ := k.balance()
	return []para{
		{refs: []string{"sun", "moon", "venus", "mars"}, text: fmt.Sprintf("Если собрать всё вместе, получается узнаваемый рисунок. Солнце %s даёт направление: %s. Луна %s подсказывает, как восстанавливаться. Венера %s говорит о том, как ты любишь, а Марс %s — о том, как добиваешься своего. Это не отдельные роли, а части одного человека, и чем лучше они знакомы друг с другом, тем свободнее ты себя чувствуешь.", sun.loc, sun.gift, moon.loc, venus.loc, mars.loc)},
		{refs: []string{"sun", "moon"}, text: practices[dominant]},
		{refs: []string{"moon"}, optional: true, text: fmt.Sprintf("Отдельного внимания заслуживает стихия, которой в карте меньше всего, — %s. Её не нужно насильно развивать, но полезно приглашать в жизнь: людьми, занятиями, местами. Именно она часто даёт то, чего не хватает для равновесия.", elementNames[weak])},
		{refs: []string{"sun"}, optional: true, text: "Вопросы ниже — не тест и не домашнее задание. Это приглашение задержаться на темах карты чуть дольше, чем длится чтение. Можно ответить на них письменно, обсудить с близким человеком или просто держать в голове несколько дней и замечать, какие ответы приходят сами."},
		{refs: []string{"sun"}, text: k.pick([]string{
			"Карта не отвечает на вопрос, кем тебе быть. Она лишь показывает материал, который дан тебе от природы, — а что из него построить, решаешь только ты. Возвращайся к этому разбору время от времени: в разные периоды жизни в нём будут откликаться разные строки.",
			"Этот разбор — не инструкция, а приглашение к разговору с собой. Перечитывай его, спорь с ним, отмечай, что отзывается сейчас и что откликнется позже. Карта не меняется, но меняешься ты, и вместе с тобой меняется то, как она читается.",
		})},
	}
}

var elementImages = map[element]string{
	fire: "пламя свечи в темноте", earth: "камень, согретый закатом", air: "лёгкое облако в лунном свете", water: "волна, отражающая звёзды",
}

var practices = map[element]string{
	fire:  "Огненной карте особенно помогают движение и ясные цели. Полезно ставить вызовы, которые зажигают, и при этом заранее договариваться с собой о паузах. Хорошо работают спорт, творчество с быстрым результатом, наставничество и любые занятия, где можно вести за собой.",
	earth: "Земной карте особенно помогают ритм и осязаемые результаты. Полезно делить большие цели на конкретные шаги и отмечать каждый пройденный. Хорошо работают ремёсла, работа с телом, сад, кухня, финансовое планирование — всё, что даёт ощущение почвы.",
	air:   "Воздушной карте особенно помогают разговоры и пространство для мысли. Полезно вести записи, обсуждать идеи с людьми разного склада и учиться новому. Хорошо работают письмо, чтение, путешествия и сообщества по интересам.",
	water: "Водной карте особенно помогают тишина и бережный ритм. Полезно оставлять время на уединение, следить за тем, чьи эмоции ты несёшь, и выражать чувства через творчество. Хорошо работают музыка, вода, дневник и близкие отношения, в которых можно не бояться своей уязвимости.",
}

func (k *composer) summary() string {
	sun, moon := k.sign("sun"), k.sign("moon")
	dominant, _, _ := k.balance()
	tasks := map[element]string{
		fire:  "направлять энтузиазм в дела, которые стоит доводить до конца",
		earth: "строить надёжное, не забывая о радости и гибкости",
		air:   "соединять ясный ум с живым чувством",
		water: "доверять интуиции и беречь свои границы",
	}
	return fmt.Sprintf("Солнце %s даёт тебе %s, а Луна %s окрашивает чувства %s. Преобладающая стихия карты — %s, и главная задача, которая из этого следует, — %s.",
		sun.loc, sun.gift, moon.loc, moon.tone, elementNames[dominant], tasks[dominant])
}

func (k *composer) questions() []string {
	sun, moon, venus, saturn := k.sign("sun"), k.sign("moon"), k.sign("venus"), k.sign("saturn")
	_, weak, _ := k.balance()
	return []string{
		fmt.Sprintf("Где в твоей жизни сейчас есть место для того, что даёт Солнце %s: %s?", sun.loc, sun.gift),
		fmt.Sprintf("Как в твоей жизни проявляется %s, и что помогает с этим справиться?", moon.shadow),
		"Что помогает тебе восстановиться, когда эмоций становится слишком много?",
		fmt.Sprintf("Есть ли в твоих отношениях %s?", venus.need),
		"Ради какой цели тебе хочется действовать упорно и долго?",
		fmt.Sprintf("Где в твоей жизни сейчас звучит тема Сатурна %s — ответственности, границ и терпения?", saturn.loc),
		fmt.Sprintf("Что изменится, если ты позволишь себе чуть больше %s?", elementGen[weak]),
	}
}

func (k *composer) visualConcept() string {
	sun, moon := k.sign("sun"), k.sign("moon")
	dominant, _, _ := k.balance()
	return fmt.Sprintf("Вертикальная иллюстрация 2:3 в стилистике первого экрана: огромная тёмная планета с золотой кромкой света над ночным горизонтом, глубокое тёмно-синее небо, редкие звёзды, тёплое янтарное сияние у линии гор. В небе угадываются мотивы карты: %s и %s. Общее настроение — стихия %s, спокойно и торжественно, без текста и без знаков интерфейса.",
		sun.image, moon.image, elementGen[dominant])
}

func (k *composer) symbols() []string {
	out := []string{k.sign("sun").image, k.sign("moon").image}
	if k.c.known() {
		out = append(out, signAt(k.c.Angles["asc"]).image)
	}
	dominant, _, _ := k.balance()
	out = append(out, k.sign("venus").image, elementImages[dominant], "золотая кромка планеты", "ночной горизонт с линией гор")
	var uniq []string
	for _, s := range out {
		if !slices.Contains(uniq, s) {
			uniq = append(uniq, s)
		}
	}
	return uniq[:min(len(uniq), 5)]
}
