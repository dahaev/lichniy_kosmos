package natal

import "fmt"

// Body is one of the ten chart bodies, in the contract order Sun → Pluto.
type Body int

// Chart bodies (ARCH §12.1).
const (
	Sun Body = iota
	Moon
	Mercury
	Venus
	Mars
	Jupiter
	Saturn
	Uranus
	Neptune
	Pluto
)

// BodyCount is the number of chart bodies.
const BodyCount = 10

// Bodies lists the chart bodies in contract order.
var Bodies = [BodyCount]Body{Sun, Moon, Mercury, Venus, Mars, Jupiter, Saturn, Uranus, Neptune, Pluto}

var bodyIDs = [BodyCount]string{"sun", "moon", "mercury", "venus", "mars", "jupiter", "saturn", "uranus", "neptune", "pluto"}

// Valid reports whether b is one of the ten chart bodies.
func (b Body) Valid() bool { return b >= Sun && b <= Pluto }

// ID is the contract BodyId.
func (b Body) ID() string {
	if !b.Valid() {
		return fmt.Sprintf("body(%d)", int(b))
	}
	return bodyIDs[b]
}

func (b Body) String() string { return b.ID() }

// luminary reports whether b is the Sun or the Moon, which are never
// retrograde (ARCH §12.1).
func (b Body) luminary() bool { return b == Sun || b == Moon }

// Sign is a tropical zodiac sign, 0 = Aries … 11 = Pisces.
type Sign int

var signIDs = [12]string{
	"aries", "taurus", "gemini", "cancer", "leo", "virgo",
	"libra", "scorpio", "sagittarius", "capricorn", "aquarius", "pisces",
}

// ID is the contract SignId.
func (s Sign) ID() string {
	if s < 0 || s > 11 {
		return fmt.Sprintf("sign(%d)", int(s))
	}
	return signIDs[s]
}

func (s Sign) String() string { return s.ID() }

// SignOf returns the sign of a full-precision longitude.
func SignOf(lon float64) Sign { return Sign(int(Normalize(lon) / 30)) }
