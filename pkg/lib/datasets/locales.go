package datasets

// locale is one embedded faker-like table set. Every value is invented or a
// common given name or place; nothing is read from a real data set.
type locale struct {
	name      string
	first     []string
	last      []string
	streets   []string
	cities    []string
	regions   []string
	phoneMask string
	postMask  string
	// addrFmt uses {num}, {street}, {city}, {region} and {postal}.
	addrFmt string
}

var localeNames = []string{"de_DE", "en_GB", "en_US", "es_ES"}

var localeByName = map[string]*locale{
	"en_US": {
		name:      "en_US",
		first:     []string{"James", "Mary", "Robert", "Patricia", "John", "Jennifer", "Michael", "Linda", "David", "Elizabeth", "William", "Barbara", "Richard", "Susan", "Joseph", "Jessica", "Thomas", "Sarah", "Daniel", "Karen", "Matthew", "Nancy", "Anthony", "Lisa"},
		last:      []string{"Smith", "Johnson", "Williams", "Brown", "Jones", "Garcia", "Miller", "Davis", "Rodriguez", "Martinez", "Hernandez", "Lopez", "Wilson", "Anderson", "Thomas", "Taylor", "Moore", "Jackson", "Martin", "Lee", "Perez", "Thompson", "White", "Harris"},
		streets:   []string{"Maple Street", "Oak Avenue", "Pine Road", "Cedar Lane", "Elm Street", "Washington Boulevard", "Lake Drive", "Hillcrest Way", "Sunset Avenue", "River Road"},
		cities:    []string{"Springfield", "Riverton", "Franklin", "Georgetown", "Fairview", "Madison", "Clinton", "Salem", "Greenville", "Bristol"},
		regions:   []string{"CA", "NY", "TX", "WA", "IL", "OH", "FL", "GA", "NC", "PA"},
		phoneMask: "+1 %##-555-01##",
		postMask:  "#####",
		addrFmt:   "{num} {street}, {city}, {region} {postal}",
	},
	"en_GB": {
		name:      "en_GB",
		first:     []string{"Oliver", "Amelia", "George", "Olivia", "Harry", "Isla", "Jack", "Emily", "Jacob", "Poppy", "Charlie", "Ava", "Thomas", "Isabella", "Oscar", "Sophia", "William", "Grace", "Henry", "Lily"},
		last:      []string{"Taylor", "Davies", "Evans", "Thomas", "Roberts", "Walker", "Wright", "Robinson", "Thompson", "White", "Hughes", "Edwards", "Green", "Hall", "Wood", "Harris", "Lewis", "Clarke", "Turner", "Cooper"},
		streets:   []string{"High Street", "Station Road", "Church Lane", "Victoria Road", "Mill Lane", "Park Avenue", "The Green", "Manor Road", "Queens Road", "King Street"},
		cities:    []string{"Ashford", "Brampton", "Carlton", "Dunmore", "Eastleigh", "Fairford", "Grantham", "Hartley", "Kingsbury", "Linton"},
		regions:   []string{"Kent", "Essex", "Surrey", "Devon", "Dorset", "Norfolk", "Suffolk", "Cumbria", "Durham", "Rutland"},
		phoneMask: "+44 7### ######",
		postMask:  "@@# #@@",
		addrFmt:   "{num} {street}, {city}, {postal}",
	},
	"es_ES": {
		name:      "es_ES",
		first:     []string{"Antonio", "Maria", "Manuel", "Carmen", "Jose", "Ana", "Francisco", "Isabel", "David", "Laura", "Javier", "Marta", "Daniel", "Lucia", "Carlos", "Elena", "Miguel", "Paula", "Alejandro", "Sara"},
		last:      []string{"Garcia", "Gonzalez", "Rodriguez", "Fernandez", "Lopez", "Martinez", "Sanchez", "Perez", "Gomez", "Martin", "Jimenez", "Ruiz", "Hernandez", "Diaz", "Moreno", "Alvarez", "Romero", "Navarro", "Torres", "Dominguez"},
		streets:   []string{"Calle Mayor", "Calle Real", "Avenida de la Constitucion", "Calle del Sol", "Plaza Nueva", "Calle Cervantes", "Paseo del Prado", "Calle Alcala", "Camino Viejo", "Calle de la Luna"},
		cities:    []string{"Villanueva", "Santa Cruz", "San Roque", "La Vega", "El Puerto", "Valdemoro", "Torrelles", "Alcazar", "Montijo", "Cabezon"},
		regions:   []string{"Madrid", "Sevilla", "Valencia", "Murcia", "Toledo", "Leon", "Burgos", "Cadiz", "Girona", "Navarra"},
		phoneMask: "+34 6## ### ###",
		postMask:  "#####",
		addrFmt:   "{street} {num}, {postal} {city}",
	},
	"de_DE": {
		name:      "de_DE",
		first:     []string{"Lukas", "Anna", "Leon", "Marie", "Finn", "Sophie", "Paul", "Lena", "Jonas", "Hannah", "Felix", "Laura", "Maximilian", "Julia", "Elias", "Clara", "Noah", "Emma", "Ben", "Mia"},
		last:      []string{"Mueller", "Schmidt", "Schneider", "Fischer", "Weber", "Meyer", "Wagner", "Becker", "Schulz", "Hoffmann", "Koch", "Richter", "Klein", "Wolf", "Schroeder", "Neumann", "Schwarz", "Zimmermann", "Braun", "Krueger"},
		streets:   []string{"Hauptstrasse", "Bahnhofstrasse", "Gartenstrasse", "Schulstrasse", "Dorfstrasse", "Lindenstrasse", "Bergstrasse", "Waldweg", "Kirchweg", "Mozartstrasse"},
		cities:    []string{"Neustadt", "Altdorf", "Wiesental", "Bergheim", "Steinbach", "Lindau", "Rheinau", "Waldkirch", "Seefeld", "Hohenau"},
		regions:   []string{"Bayern", "Hessen", "Sachsen", "Hamburg", "Berlin", "Bremen", "Saarland", "Thueringen", "Brandenburg", "Schleswig"},
		phoneMask: "+49 15## #######",
		postMask:  "#####",
		addrFmt:   "{street} {num}, {postal} {city}",
	},
}

var emailDomains = []string{"example.com", "example.org", "example.net"}

var textWords = []string{
	"order", "invoice", "account", "profile", "update", "request", "payment", "refund", "ticket", "review",
	"delivery", "address", "shipment", "support", "contact", "status", "report", "balance", "history", "notice",
	"please", "check", "confirm", "customer", "service", "product", "return", "weekly", "monthly", "pending",
}

var loremWords = []string{
	"lorem", "ipsum", "dolor", "sit", "amet", "consectetur", "adipiscing", "elit", "sed", "do", "eiusmod",
	"tempor", "incididunt", "ut", "labore", "et", "dolore", "magna", "aliqua", "enim", "ad", "minim", "veniam",
	"quis", "nostrud", "exercitation", "ullamco", "laboris", "nisi", "aliquip", "ex", "ea", "commodo", "consequat",
	"duis", "aute", "irure", "in", "reprehenderit", "voluptate", "velit", "esse", "cillum", "fugiat", "nulla",
}
