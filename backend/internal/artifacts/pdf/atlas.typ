// «Личный космос 2.0» — личный атлас (ARCH §14, шаблон atlas/1).
// Данные приходят из data.json (artifacts.PDFInput); строки выводятся как
// текст, без интерпретации разметки. Шрифты — Cormorant Garamond и Manrope
// (OFL), те же, что на сайте; системные шрифты не используются.

#let data = json("data.json")

// --- Токены (DESIGN_SYSTEM §4) ---------------------------------------------
#let bg = rgb("#07111d")
#let bg-raised = rgb("#0d1925")
#let ink = rgb("#eee9df")
#let muted = rgb("#aeb7bd")
#let faint = rgb("#798794")
#let gold = rgb("#c8aa77")
#let gold-light = rgb("#e3c994")
#let line-col = rgb(225, 218, 207, 38)

#let serif = "Cormorant Garamond"
#let sans = "Manrope"

#set document(title: "Личный космос — " + data.name, author: "Личный космос")
#set text(font: sans, size: 9.9pt, fill: ink, lang: "ru", hyphenate: true, weight: 400, number-type: "lining")
#set par(justify: true, leading: 0.82em, spacing: 1.05em, linebreaks: "optimized")

// Микроподпись: uppercase с увеличенным tracking.
#let overline(body, color: gold, size: 6.6pt) = text(size: size, fill: color, tracking: 0.28em, weight: 500, upper(body))
#let hairline(width: 100%, color: line-col) = line(length: width, stroke: 0.4pt + color)
#let display(body, size: 30pt, color: gold-light) = text(font: serif, style: "italic", weight: 400, size: size, fill: color, body)

// Фон страниц: ночь и редкие звёзды.
#let night(dense: false) = {
  place(top + left, image(if dense { "stars-dense.svg" } else { "stars.svg" }, width: 100%, height: 100%))
}

#let folio(n) = text(size: 6.6pt, fill: faint, tracking: 0.2em, if n < 10 { "0" + str(n) } else { str(n) })

#set page(
  paper: "a4",
  fill: bg,
  margin: (top: 26mm, bottom: 24mm, left: 24mm, right: 24mm),
  background: night(),
  footer: context {
    set text(size: 6.6pt, fill: faint)
    grid(
      columns: (1fr, auto),
      overline("Личный космос · " + data.name, color: faint, size: 6pt),
      folio(here().page()),
    )
  },
  footer-descent: 40%,
)

// --- 1. Обложка ---------------------------------------------------------------
#page(margin: 0pt, footer: none, background: image("stars-cover.svg", width: 100%, height: 100%))[
  #place(top + left, image("illustration.png", width: 100%, height: 74%, fit: "cover"))
  #place(top + left, rect(width: 100%, height: 34%, fill: gradient.linear(bg.transparentize(35%), bg.transparentize(100%), angle: 90deg)))
  #place(top + left, dy: 38%, rect(width: 100%, height: 36.2%, fill: gradient.linear(bg.transparentize(100%), bg.transparentize(30%), bg, angle: 90deg)))
  #place(top + left, dy: 74%, rect(width: 100%, height: 26%, fill: bg.transparentize(100%)))
  #place(top + left, image("orbits.svg", width: 100%, height: 100%))
  #place(top + left, dx: 24mm, dy: 22mm, overline("Личный атлас", color: gold-light))
  #place(top + right, dx: -24mm, dy: 22mm, overline("Личный космос", color: ink.transparentize(25%)))
  #place(bottom + left, dx: 24mm, dy: -30mm, block(width: 162mm)[
    #set par(justify: false, leading: 0.32em)
    #text(size: 34pt, weight: 300, fill: ink, tracking: -0.01em, data.name + ",") \
    #display("твой личный космос.", size: 44pt)
    #v(9mm)
    #hairline(width: 40mm, color: gold.transparentize(40%))
    #v(4mm)
    #set text(size: 8.4pt, fill: muted)
    #data.birth.date #h(0.6em) · #h(0.6em) #data.birth.time #h(0.6em) · #h(0.6em) #data.birth.place
  ])
]

// --- 2. Паспорт карты и содержание --------------------------------------------
#page[
  #overline("Паспорт карты")
  #v(6mm)
  #block(width: 120mm, {
    set par(justify: false, leading: 0.35em)
    display(data.birth.date, size: 34pt, color: ink)
  })
  #v(10mm)
  #let field(label, value, note: none) = block(breakable: false, {
    overline(label, color: faint, size: 6pt)
    v(1.6mm)
    text(size: 11pt, fill: ink, value)
    if note != none and note != "" { linebreak(); text(size: 8.4pt, fill: muted, note) }
  })
  #grid(
    columns: (1fr, 1fr, 1fr),
    column-gutter: 8mm,
    row-gutter: 8mm,
    field("Имя", data.name),
    field("Время", data.birth.time),
    field("Часовой пояс", data.birth.zone),
    grid.cell(colspan: 2, field("Место", data.birth.place, note: data.birth.region)),
    field("Координаты", data.birth.coords),
  )
  #if data.mode_note != "" {
    v(7mm)
    block(width: 120mm, text(size: 8.4pt, fill: muted, data.mode_note))
  }
  #v(1fr)
  #hairline()
  #v(7mm)
  #grid(
    columns: (38mm, 1fr),
    overline("Главное"),
    {
      set par(justify: false, leading: 0.55em)
      text(font: serif, size: 15.5pt, weight: 500, fill: ink, data.summary)
    },
  )
  #v(1fr)
  #hairline()
  #v(7mm)
  #grid(
    columns: (38mm, 1fr),
    overline("Содержание"),
    {
      set text(size: 9pt)
      let row(num, title, target) = context {
        let p = locate(target).page()
        grid(
          columns: (9mm, 1fr, auto),
          text(fill: gold, num),
          link(target, text(fill: ink, title)),
          text(fill: faint, if p < 10 { "0" + str(p) } else { str(p) }),
        )
        v(2.2mm)
      }
      row("◦", "Карта неба", <chart>)
      for ch in data.chapters { row(ch.number, ch.title, label("chapter-" + ch.key)) }
      row("◦", "Вопросы для размышления", <questions>)
    },
  )
]

// --- 3. Карта ------------------------------------------------------------------
#let wheel-side = 440pt
#page(background: night(dense: true))[
  #overline("Натальная карта") <chart>
  #v(3mm)
  #display(data.chart_title, size: 26pt, color: ink)
  #v(4mm)
  #align(center, box(width: wheel-side, height: wheel-side, {
    place(top + left, image("wheel.svg", width: wheel-side, height: wheel-side))
    for l in data.wheel_labels {
      let (size, fill, weight, track) = if l.kind == "axis" { (6.8pt, gold-light, 600, 0.14em) } else if l.kind == "house" { (6.4pt, faint, 500, 0em) } else { (5.6pt, muted, 500, 0em) }
      place(top + left, dx: l.x * wheel-side - 10pt, dy: l.y * wheel-side - 4pt,
        box(width: 20pt, height: 8pt, align(center + horizon, text(size: size, fill: fill, weight: weight, tracking: track, l.text))))
    }
  }))
  #v(1fr)
  #let body-row(b) = grid(
    columns: (5mm, 22mm, 1fr, auto),
    column-gutter: 1.5mm,
    align: (left + horizon, left + horizon, left + horizon, right + horizon),
    box(image("glyphs/" + b.id + ".svg", width: 3.6mm)),
    text(size: 8.6pt, fill: ink, b.name),
    text(size: 8.6pt, fill: muted, b.sign + if b.degree != "" { "  " + b.degree } else { "" }),
    text(size: 6.4pt, fill: gold, tracking: 0.08em, if b.retrograde != "" { upper(b.retrograde) } else { "" }),
  )
  #let half = calc.ceil(data.bodies.len() / 2)
  #grid(
    columns: (1fr, 1fr),
    column-gutter: 12mm,
    stack(spacing: 2.6mm, ..data.bodies.slice(0, half).map(body-row)),
    stack(spacing: 2.6mm, ..data.bodies.slice(half).map(body-row)),
  )
]

// --- 4. Аспекты, оси и дома ---------------------------------------------------
#page[
  #overline("Связи и опоры")
  #v(3mm)
  #display("Аспекты", size: 26pt, color: ink)
  #v(2mm)
  #block(width: 128mm, text(size: 8.6pt, fill: muted)[
    Аспекты — угловые расстояния между планетами. Золотые линии на карте — гармоничные связи (трин, секстиль), серебряные — напряжённые (квадрат, оппозиция), дуги у центра — соединения.
  ])
  #v(6mm)
  #let tone-col(t) = if t == "soft" { gold } else if t == "hard" { rgb("#b8c6dc") } else { gold-light }
  #let aspect-row(a) = block(breakable: false, below: 0pt, {
    grid(
      columns: (4mm, 4mm, 4mm, 1fr, auto),
      column-gutter: 1.6mm,
      align: horizon,
      box(image("glyphs/" + a.A + ".svg", width: 3.4mm)),
      box(width: 4mm, align(center, line(length: 3mm, stroke: 0.6pt + tone-col(a.tone)))),
      box(image("glyphs/" + a.B + ".svg", width: 3.4mm)),
      text(size: 8.6pt, fill: ink, a.text),
      text(size: 7.4pt, fill: tone-col(a.tone), a.name + if a.orb != "" { " · " + a.orb } else { "" }),
    )
    v(1.2mm)
    hairline()
    v(1.3mm)
  })
  #if data.aspects.len() == 0 {
    text(fill: muted, "Между телами этой карты нет точных аспектов в пределах орбисов.")
  } else {
    let half = calc.ceil(data.aspects.len() / 2)
    grid(
      columns: (1fr, 1fr),
      column-gutter: 12mm,
      { for a in data.aspects.slice(0, half) { aspect-row(a) } },
      { for a in data.aspects.slice(half) { aspect-row(a) } },
    )
  }
  #if data.angles.len() > 0 {
    v(1fr)
    overline("Оси и дома")
    v(4mm)
    grid(
      columns: (1fr, 1fr, 1fr, 1fr),
      column-gutter: 6mm,
      ..data.angles.map(a => block({
        text(size: 7pt, fill: gold-light, weight: 600, tracking: 0.14em, a.code)
        linebreak()
        text(size: 8.4pt, fill: ink, a.name)
        linebreak()
        text(size: 8.4pt, fill: muted, a.value)
      })),
    )
    if data.houses.len() > 0 {
      v(6mm)
      grid(
        columns: (1fr,) * 6,
        column-gutter: 4mm,
        row-gutter: 3mm,
        ..data.houses.map(h => block({
          text(size: 6.4pt, fill: faint, tracking: 0.14em, upper("Дом " + str(h.number)))
          linebreak()
          text(size: 8pt, fill: muted, h.value)
        })),
      )
    }
  } else {
    v(1fr)
  }
  #if data.warnings.len() > 0 or data.mode_note != "" {
    v(8mm)
    hairline()
    v(4mm)
    set text(size: 8pt, fill: muted)
    if data.mode_note != "" { par(data.mode_note) }
    for w in data.warnings { par(w) }
  }
]

// --- 5. Главы ------------------------------------------------------------------
#let chapter(ch) = {
  pagebreak(weak: true)
  grid(
    columns: (38mm, 1fr),
    [
      #text(font: serif, style: "italic", size: 54pt, fill: gold, weight: 300, ch.number)
      #v(-4mm)
      #overline("Глава", color: faint, size: 6pt)
    ],
    [
      #v(9mm)
      #set par(justify: false, leading: 0.3em)
      #display(ch.title, size: 30pt, color: ink)
      #label("chapter-" + ch.key)
    ],
  )
  v(7mm)
  grid(
    columns: (38mm, 1fr),
    [],
    {
      let (lede, ..rest) = ch.paragraphs
      block(below: 1.3em, {
        set par(justify: false, leading: 0.5em)
        text(font: serif, size: 14.2pt, weight: 500, fill: ink, lede)
      })
      for p in rest { par(p) }
    },
  )
}

#let interlude() = page(margin: 0pt, footer: none, background: none)[
  #place(top + left, image("illustration.png", width: 100%, height: 100%, fit: "cover"))
  #place(bottom + left, rect(width: 100%, height: 30%, fill: gradient.linear(bg.transparentize(100%), bg.transparentize(15%), angle: 90deg)))
  #place(bottom + left, dx: 24mm, dy: -20mm, block(width: 120mm)[
    #overline("Иллюстрация", color: gold-light)
    #v(2mm)
    #text(size: 8.4pt, fill: ink.transparentize(15%))[Образ, созданный по мотивам твоей карты.]
  ])
]

#let half = calc.ceil(data.chapters.len() / 2)
#for (i, ch) in data.chapters.enumerate() {
  if i == half { interlude() }
  chapter(ch)
}

// --- 6. Вопросы ----------------------------------------------------------------
#pagebreak(weak: true)
#overline("Для тебя") <questions>
#v(3mm)
#display("Вопросы для размышления", size: 30pt, color: ink)
#v(3mm)
#block(width: 120mm, text(size: 8.6pt, fill: muted)[Вернись к ним через несколько дней. Ответы не нужно никому показывать — они только для тебя.])
#v(6mm)
#for (i, q) in data.questions.enumerate() {
  block(breakable: false, {
    grid(
      columns: (12mm, 1fr),
      text(font: serif, style: "italic", size: 18pt, fill: gold, str(i + 1) + "."),
      {
        set par(justify: false, leading: 0.5em)
        text(font: serif, size: 13.5pt, weight: 500, fill: ink, q)
        v(7mm)
        hairline(color: rgb(225, 218, 207, 30))
      },
    )
    v(4.5mm)
  })
}

// --- 7. Задняя обложка ---------------------------------------------------------
#page(footer: none, background: night(dense: true))[
  #v(1fr)
  #align(center)[
    #box(image("wheel.svg", width: 46mm))
    #v(12mm)
    #text(size: 22pt, weight: 300, fill: ink)[Бесконечность] \
    #display("начинается внутри", size: 28pt)
    #v(12mm)
    #overline("Личный космос", color: gold)
    #v(3mm)
    #text(size: 7.4pt, fill: faint)[Атлас собран #data.created для #data.name]
  ]
  #v(1fr)
]
