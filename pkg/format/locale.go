package format

// DateOrder selects the field order used by numeric localized dates.
type DateOrder uint8

const (
	// DateOrderMDY is month/day/year (en-US).
	DateOrderMDY DateOrder = iota
	// DateOrderDMY is day/month/year (most comma-decimal locales).
	DateOrderDMY
	// DateOrderYMD is year/month/day.
	DateOrderYMD
)

// InputLocale controls localized formula/numeric-text parsing and input
// formatting. Internal formula representation and .xlsx files stay canonical
// en-US; this table is the translation seam.
type InputLocale struct {
	Decimal        rune
	Thousands      rune
	ArgSep         rune
	ArrayColSep    rune
	ArrayRowSep    rune
	CurrencySymbol string
	CaseLocale     string
	// DateOrder controls the day/month/year order accepted by localized date
	// parsing; zero is DateOrderMDY.
	DateOrder DateOrder
	// DateSep is the preferred numeric date separator; zero defaults to '/'.
	DateSep rune
	// TimeSep is the preferred clock separator; zero defaults to ':'.
	TimeSep rune
	// Locale supplies localized month/weekday/AM-PM names for date/time input
	// parsing. Zero-valued names fall back to English.
	Locale Locale
	// FuncAliases maps localized (case-insensitive) function/boolean names to
	// canonical English names, for example "SOMME" -> "SUM".
	FuncAliases map[string]string
	// ErrorAliases maps localized (case-insensitive) error literals to their
	// canonical en-US form, for example "#WERT!" -> "#VALUE!".
	ErrorAliases map[string]string
}

func errorAliasesDE() map[string]string {
	return map[string]string{
		"#WERT!":     "#VALUE!",
		"#BEZUG!":    "#REF!",
		"#ZAHL!":     "#NUM!",
		"#NV":        "#N/A",
		"#ÜBERLAUF!": "#SPILL!",
	}
}

func errorAliasesFR() map[string]string {
	return map[string]string{
		"#VALEUR!": "#VALUE!",
		"#NOM?":    "#NAME?",
		"#NOMBRE!": "#NUM!",
	}
}

func errorAliasesES() map[string]string {
	return map[string]string{
		"#¡VALOR!":          "#VALUE!",
		"#¡REF!":            "#REF!",
		"#¡NUM!":            "#NUM!",
		"#¡DIV/0!":          "#DIV/0!",
		"#¿NOMBRE?":         "#NAME?",
		"#¡NULO!":           "#NULL!",
		"#¡DESBORDAMIENTO!": "#SPILL!",
		"#¡CALC!":           "#CALC!",
		"#¡CAMPO!":          "#FIELD!",
	}
}

func errorAliasesIT() map[string]string {
	return map[string]string{
		"#VALORE!": "#VALUE!",
		"#RIF!":    "#REF!",
		"#NUM!":    "#NUM!",
		"#N/D":     "#N/A",
		"#NOME?":   "#NAME?",
		"#DIV/0!":  "#DIV/0!",
		"#NULLO!":  "#NULL!",
		"#CALC!":   "#CALC!",
	}
}

func errorAliasesPT() map[string]string {
	return map[string]string{
		"#VALOR!":         "#VALUE!",
		"#NÚM!":           "#NUM!",
		"#N/D":            "#N/A",
		"#NOME?":          "#NAME?",
		"#NULO!":          "#NULL!",
		"#DESBORDAMENTO!": "#SPILL!",
		"#CALC!":          "#CALC!",
	}
}

func errorAliasesNL() map[string]string {
	return map[string]string{
		"#WAARDE!":     "#VALUE!",
		"#VERWIJZING!": "#REF!",
		"#GETAL!":      "#NUM!",
		"#N/B":         "#N/A",
		"#NAAM?":       "#NAME?",
		"#DEEL/0!":     "#DIV/0!",
		"#NUL!":        "#NULL!",
		"#OVERLOOP!":   "#SPILL!",
		"#CALC!":       "#CALC!",
	}
}

func aliasesDE() map[string]string {
	return map[string]string{
		"SUMME": "SUM", "MITTELWERT": "AVERAGE", "ANZAHL": "COUNT",
		"ANZAHL2": "COUNTA", "ANZAHLLEEREZELLEN": "COUNTBLANK",
		"SUMMEWENN": "SUMIF", "SUMMEWENNS": "SUMIFS", "ZÄHLENWENN": "COUNTIF",
		"ZÄHLENWENNS": "COUNTIFS", "WENN": "IF", "WENNS": "IFS",
		"WENNFEHLER": "IFERROR", "WENNNV": "IFNA", "UND": "AND", "ODER": "OR",
		"XODER": "XOR", "NICHT": "NOT", "WAHR": "TRUE", "FALSCH": "FALSE",
		"ISTLEER": "ISBLANK", "ISTZAHL": "ISNUMBER", "ISTTEXT": "ISTEXT",
		"ISTLOG": "ISLOGICAL", "ISTFEHLER": "ISERROR", "ISTNV": "ISNA",
		"ISTGERADE": "ISEVEN", "ISTUNGERADE": "ISODD", "SUMMENPRODUKT": "SUMPRODUCT",
		"RUNDEN": "ROUND", "AUFRUNDEN": "ROUNDUP", "ABRUNDEN": "ROUNDDOWN",
		"GANZZAHL": "INT", "KÜRZEN": "TRUNC", "REST": "MOD", "POTENZ": "POWER",
		"WURZEL": "SQRT", "VORZEICHEN": "SIGN", "PRODUKT": "PRODUCT",
		"TEILERGEBNIS": "SUBTOTAL", "SVERWEIS": "VLOOKUP", "WVERWEIS": "HLOOKUP",
		"XVERWEIS": "XLOOKUP", "VERGLEICH": "MATCH", "WAHL": "CHOOSE",
		"ZEILE": "ROW", "SPALTE": "COLUMN", "ZEILEN": "ROWS", "SPALTEN": "COLUMNS",
		"VERSCHIEBUNG": "OFFSET", "INDIREKT": "INDIRECT", "ADRESSE": "ADDRESS",
		"LÄNGE": "LEN", "LINKS": "LEFT", "RECHTS": "RIGHT", "TEIL": "MID",
		"FINDEN": "FIND", "SUCHEN": "SEARCH", "WECHSELN": "SUBSTITUTE",
		"ERSETZEN": "REPLACE", "GLÄTTEN": "TRIM", "SÄUBERN": "CLEAN",
		"GROSS": "UPPER", "KLEIN": "LOWER", "GROSS2": "PROPER",
		"VERKETTEN": "CONCATENATE", "TEXTKETTE": "CONCAT", "TEXTVERKETTEN": "TEXTJOIN",
		"WIEDERHOLEN": "REPT", "IDENTISCH": "EXACT", "ZEICHEN": "CHAR",
		"CODE": "CODE", "WERT": "VALUE", "ZAHLENWERT": "NUMBERVALUE",
		"DATUM": "DATE", "ZEIT": "TIME", "JAHR": "YEAR", "MONAT": "MONTH",
		"TAG": "DAY", "STUNDE": "HOUR", "MINUTE": "MINUTE", "SEKUNDE": "SECOND",
		"HEUTE": "TODAY", "JETZT": "NOW", "TAGE": "DAYS", "WOCHENTAG": "WEEKDAY",
		"ARBEITSTAG": "WORKDAY", "NETTOARBEITSTAGE": "NETWORKDAYS",
		"EDATUM": "EDATE", "MONATSENDE": "EOMONTH", "DATUMDIFF": "DATEDIF",
		"RMZ": "PMT", "ZW": "FV", "BW": "PV", "ZZR": "NPER", "ZINS": "RATE",
		"NBW": "NPV", "IKV": "IRR", "AW": "SLN", "DIA": "SYD",
		"MEDIAN": "MEDIAN", "ZUFALLSZAHL": "RAND", "ZUFALLSBEREICH": "RANDBETWEEN",
		"MITTELWERTWENN": "AVERAGEIF", "MITTELWERTWENNS": "AVERAGEIFS",
		"MINWENNS": "MINIFS", "MAXWENNS": "MAXIFS", "KGRÖSSTE": "LARGE",
		"KKLEINSTE": "SMALL", "RANG.GLEICH": "RANK.EQ", "RANG.MITTELW": "RANK.AVG",
		"MODUS.EINF": "MODE.SNGL", "MODUS.VIELF": "MODE.MULT",
		"OBERGRENZE": "CEILING", "OBERGRENZE.MATH": "CEILING.MATH",
		"UNTERGRENZE": "FLOOR", "UNTERGRENZE.MATH": "FLOOR.MATH",
		"VRUNDEN": "MROUND", "GGT": "GCD", "KGV": "LCM", "FAKULTÄT": "FACT",
		"XVERGLEICH": "XMATCH", "TAG360": "DAYS360", "KALENDERWOCHE": "WEEKNUM",
		"ISOKALENDERWOCHE": "ISOWEEKNUM", "DATUMWERT": "DATEVALUE",
		"ZEITWERT": "TIMEVALUE", "BRTEILJAHRE": "YEARFRAC",
		"NETTOARBEITSTAGE.INTL": "NETWORKDAYS.INTL",
		"ARBEITSTAG.INTL":       "WORKDAY.INTL",
		"ISTKTEXT":              "ISNONTEXT", "TYP": "TYPE", "FEHLER.TYP": "ERROR.TYPE",
		"NV": "NA", "UNIZEICHEN": "UNICHAR",
		"EFFEKTIV": "EFFECT", "SEQUENZ": "SEQUENCE", "ZUFALLSMATRIX": "RANDARRAY",
		"SORTIEREN": "SORT", "SORTIERENNACH": "SORTBY", "EINDEUTIG": "UNIQUE",
		"HSTAPELN": "HSTACK", "VSTAPELN": "VSTACK", "ÜBERNEHMEN": "TAKE",
		"WEGLASSEN": "DROP", "ERWEITERN": "EXPAND",
		"SPALTENWAHL": "CHOOSECOLS", "ZEILENWAHL": "CHOOSEROWS",
		"TEXTTEILEN": "TEXTSPLIT", "TEXTVOR": "TEXTBEFORE", "TEXTNACH": "TEXTAFTER",
		"NACHZEILE": "BYROW", "NACHSPALTE": "BYCOL", "REDUZIEREN": "REDUCE",
	}
}

func aliasesFR() map[string]string {
	return map[string]string{
		"SOMME": "SUM", "MOYENNE": "AVERAGE", "NB": "COUNT", "NBVAL": "COUNTA",
		"NB.VIDE": "COUNTBLANK", "SOMME.SI": "SUMIF", "SOMME.SI.ENS": "SUMIFS",
		"NB.SI": "COUNTIF", "NB.SI.ENS": "COUNTIFS", "SI": "IF", "SI.CONDITIONS": "IFS",
		"SIERREUR": "IFERROR", "SI.NON.DISP": "IFNA", "ET": "AND", "OU": "OR",
		"OUX": "XOR", "NON": "NOT", "VRAI": "TRUE", "FAUX": "FALSE",
		"ESTVIDE": "ISBLANK", "ESTNUM": "ISNUMBER", "ESTTEXTE": "ISTEXT",
		"ESTLOGIQUE": "ISLOGICAL", "ESTERREUR": "ISERROR", "ESTNA": "ISNA",
		"EST.PAIR": "ISEVEN", "EST.IMPAIR": "ISODD", "SOMMEPROD": "SUMPRODUCT",
		"ARRONDI": "ROUND", "ARRONDI.SUP": "ROUNDUP", "ARRONDI.INF": "ROUNDDOWN",
		"ENT": "INT", "TRONQUE": "TRUNC", "MOD": "MOD", "PUISSANCE": "POWER",
		"RACINE": "SQRT", "SIGNE": "SIGN", "PRODUIT": "PRODUCT",
		"SOUS.TOTAL": "SUBTOTAL", "RECHERCHEV": "VLOOKUP", "RECHERCHEH": "HLOOKUP",
		"RECHERCHEX": "XLOOKUP", "EQUIV": "MATCH", "CHOISIR": "CHOOSE",
		"LIGNE": "ROW", "COLONNE": "COLUMN", "LIGNES": "ROWS", "COLONNES": "COLUMNS",
		"DECALER": "OFFSET", "INDIRECT": "INDIRECT", "ADRESSE": "ADDRESS",
		"NBCAR": "LEN", "GAUCHE": "LEFT", "DROITE": "RIGHT", "STXT": "MID",
		"TROUVE": "FIND", "CHERCHE": "SEARCH", "SUBSTITUE": "SUBSTITUTE",
		"REMPLACER": "REPLACE", "SUPPRESPACE": "TRIM", "EPURAGE": "CLEAN",
		"MAJUSCULE": "UPPER", "MINUSCULE": "LOWER", "NOMPROPRE": "PROPER",
		"CONCATENER": "CONCATENATE", "ASSEMB": "CONCAT", "JOINDRE.TEXTE": "TEXTJOIN",
		"REPT": "REPT", "EXACT": "EXACT", "CAR": "CHAR", "CODE": "CODE",
		"CNUM": "VALUE", "NUMERO.SITUATION": "NUMBERVALUE",
		"DATE": "DATE", "TEMPS": "TIME", "ANNEE": "YEAR", "MOIS": "MONTH",
		"JOUR": "DAY", "HEURE": "HOUR", "MINUTE": "MINUTE", "SECONDE": "SECOND",
		"AUJOURDHUI": "TODAY", "MAINTENANT": "NOW", "JOURS": "DAYS",
		"JOURSEM": "WEEKDAY", "SERIE.JOUR.OUVRE": "WORKDAY",
		"NB.JOURS.OUVRES": "NETWORKDAYS", "MOIS.DECALER": "EDATE",
		"FIN.MOIS": "EOMONTH", "DATEDIF": "DATEDIF", "VPM": "PMT", "VC": "FV",
		"VA": "PV", "NPM": "NPER", "TAUX": "RATE", "VAN": "NPV", "TRI": "IRR",
		"AMORLIN": "SLN", "SYD": "SYD", "ALEA": "RAND", "ALEA.ENTRE.BORNES": "RANDBETWEEN",
		"MOYENNE.SI": "AVERAGEIF", "MOYENNE.SI.ENS": "AVERAGEIFS",
		"MIN.SI.ENS": "MINIFS", "MAX.SI.ENS": "MAXIFS",
		"GRANDE.VALEUR": "LARGE", "PETITE.VALEUR": "SMALL",
		"RANG.EQ": "RANK.EQ", "RANG.MOYENNE": "RANK.AVG",
		"MODE.SIMPLE": "MODE.SNGL", "MODE.MULTIPLE": "MODE.MULT",
		"PLAFOND": "CEILING", "PLANCHER": "FLOOR", "PLAFOND.MATH": "CEILING.MATH",
		"PLANCHER.MATH": "FLOOR.MATH", "ARRONDI.AU.MULTIPLE": "MROUND",
		"PGCD": "GCD", "PPCM": "LCM", "JOURS360": "DAYS360",
		"NO.SEMAINE": "WEEKNUM", "NO.SEMAINE.ISO": "ISOWEEKNUM",
		"FRACTION.ANNEE": "YEARFRAC", "NB.JOURS.OUVRES.INTL": "NETWORKDAYS.INTL",
		"SERIE.JOUR.OUVRE.INTL": "WORKDAY.INTL",
		"ESTNONTEXTE":           "ISNONTEXT", "ERREUR.TYPE": "ERROR.TYPE", "UNICAR": "UNICHAR",
		"FEUILLE": "SHEET", "FEUILLES": "SHEETS", "FORMULETEXTE": "FORMULATEXT",
		"ESTFORMULE": "ISFORMULA", "CELLULE": "CELL", "ZONES": "AREAS",
		"FILTRE": "FILTER", "TRIER": "SORT", "TRIERPAR": "SORTBY",
		"ALEA.MATRICE": "RANDARRAY", "ASSEMB.H": "HSTACK", "ASSEMB.V": "VSTACK",
		"FRACTIONNER.TEXTE": "TEXTSPLIT", "TEXTE.AVANT": "TEXTBEFORE",
		"TEXTE.APRES": "TEXTAFTER", "REDUIRE": "REDUCE",
		"PARLIGNE": "BYROW", "PARCOLONNE": "BYCOL",
	}
}

func aliasesES() map[string]string {
	return map[string]string{
		"SUMA": "SUM", "PROMEDIO": "AVERAGE", "CONTAR": "COUNT",
		"CONTARA": "COUNTA", "CONTAR.BLANCO": "COUNTBLANK",
		"SUMAR.SI": "SUMIF", "SUMAR.SI.CONJUNTO": "SUMIFS",
		"CONTAR.SI": "COUNTIF", "CONTAR.SI.CONJUNTO": "COUNTIFS",
		"SI": "IF", "SI.CONJUNTO": "IFS", "SI.ERROR": "IFERROR", "SI.ND": "IFNA",
		"Y": "AND", "O": "OR", "XO": "XOR", "NO": "NOT",
		"VERDADERO": "TRUE", "FALSO": "FALSE",
		"ESBLANCO": "ISBLANK", "ESNUMERO": "ISNUMBER", "ESTEXTO": "ISTEXT",
		"ESLOGICO": "ISLOGICAL", "ESERROR": "ISERROR", "ESNOD": "ISNA",
		"ES.PAR": "ISEVEN", "ES.IMPAR": "ISODD", "SUMAPRODUCTO": "SUMPRODUCT",
		"REDONDEAR": "ROUND", "REDONDEAR.MAS": "ROUNDUP",
		"REDONDEAR.MENOS": "ROUNDDOWN", "ENTERO": "INT", "TRUNCAR": "TRUNC",
		"RESIDUO": "MOD", "POTENCIA": "POWER", "RAIZ": "SQRT", "SIGNO": "SIGN",
		"PRODUCTO": "PRODUCT", "SUBTOTALES": "SUBTOTAL", "BUSCARV": "VLOOKUP",
		"BUSCARH": "HLOOKUP", "BUSCARX": "XLOOKUP", "COINCIDIR": "MATCH",
		"ELEGIR": "CHOOSE", "FILA": "ROW", "COLUMNA": "COLUMN", "FILAS": "ROWS",
		"COLUMNAS": "COLUMNS", "DESREF": "OFFSET", "INDIRECTO": "INDIRECT",
		"DIRECCION": "ADDRESS", "LARGO": "LEN", "IZQUIERDA": "LEFT",
		"DERECHA": "RIGHT", "EXTRAE": "MID", "ENCONTRAR": "FIND",
		"HALLAR": "SEARCH", "SUSTITUIR": "SUBSTITUTE", "REEMPLAZAR": "REPLACE",
		"ESPACIOS": "TRIM", "LIMPIAR": "CLEAN", "MAYUSC": "UPPER",
		"MINUSC": "LOWER", "NOMPROPIO": "PROPER", "CONCATENAR": "CONCATENATE",
		"CONCAT": "CONCAT", "UNIRCADENAS": "TEXTJOIN", "REPETIR": "REPT",
		"IGUAL": "EXACT", "CARACTER": "CHAR", "CODIGO": "CODE",
		"VALOR": "VALUE", "VALOR.NUMERO": "NUMBERVALUE",
		"FECHA": "DATE", "TIEMPO": "TIME", "AÑO": "YEAR", "MES": "MONTH",
		"DÍA": "DAY", "HORA": "HOUR", "MINUTO": "MINUTE", "SEGUNDO": "SECOND",
		"HOY": "TODAY", "AHORA": "NOW", "DÍAS": "DAYS", "DIASEM": "WEEKDAY",
		"DIA.LAB": "WORKDAY", "DIAS.LAB": "NETWORKDAYS",
		"FECHA.MES": "EDATE", "FIN.MES": "EOMONTH", "SIFECHA": "DATEDIF",
		"DATEDIF": "DATEDIF", "PAGO": "PMT", "VF": "FV", "VA": "PV",
		"NPER": "NPER", "TASA": "RATE", "VAN": "NPV", "TIR": "IRR",
		"ALEATORIO": "RAND", "ALEATORIO.ENTRE": "RANDBETWEEN",
		"PROMEDIO.SI": "AVERAGEIF", "PROMEDIO.SI.CONJUNTO": "AVERAGEIFS",
		"MIN.SI.CONJUNTO": "MINIFS", "MAX.SI.CONJUNTO": "MAXIFS",
		"K.ESIMO.MAYOR": "LARGE", "K.ESIMO.MENOR": "SMALL",
		"JERARQUIA.EQV": "RANK.EQ", "JERARQUIA.MEDIA": "RANK.AVG",
		"MODA.UNO": "MODE.SNGL", "MODA.VARIOS": "MODE.MULT",
		"MULTIPLO.SUPERIOR": "CEILING", "MULTIPLO.SUPERIOR.MAT": "CEILING.MATH",
		"MULTIPLO.INFERIOR": "FLOOR", "MULTIPLO.INFERIOR.MAT": "FLOOR.MATH",
		"REDOND.MULT": "MROUND", "M.C.D": "GCD", "M.C.M": "LCM",
		"COINCIDIRX": "XMATCH", "DIAS360": "DAYS360",
		"NUM.DE.SEMANA": "WEEKNUM", "ISO.NUM.DE.SEMANA": "ISOWEEKNUM",
		"FECHANUMERO": "DATEVALUE", "HORANUMERO": "TIMEVALUE",
		"FRAC.AÑO": "YEARFRAC", "DIAS.LAB.INTL": "NETWORKDAYS.INTL",
		"DIA.LAB.INTL": "WORKDAY.INTL", "ESNOTEXTO": "ISNONTEXT",
		"TIPO": "TYPE", "TIPO.DE.ERROR": "ERROR.TYPE", "NOD": "NA",
		"UNICAR": "UNICHAR", "EFECTIVO": "EFFECT", "SECUENCIA": "SEQUENCE",
		"MATRIZALEAT": "RANDARRAY", "ORDENAR": "SORT", "ORDENARPOR": "SORTBY",
		"UNICOS": "UNIQUE", "APILARH": "HSTACK", "APILARV": "VSTACK",
		"TOMAR": "TAKE", "SOLTAR": "DROP", "EXPANDIR": "EXPAND",
		"ELEGIRCOLUMNAS": "CHOOSECOLS", "ELEGIRFILAS": "CHOOSEROWS",
		"DIVIDIRTEXTO": "TEXTSPLIT", "TEXTOANTES": "TEXTBEFORE",
		"TEXTODESPUES": "TEXTAFTER", "PORFILA": "BYROW", "PORCOLUMNA": "BYCOL",
		"REDUCIR": "REDUCE",
	}
}

func aliasesIT() map[string]string {
	return map[string]string{
		"SOMMA": "SUM", "MEDIA": "AVERAGE", "CONTA.NUMERI": "COUNT",
		"CONTA.VALORI": "COUNTA", "CONTA.VUOTE": "COUNTBLANK",
		"SOMMA.SE": "SUMIF", "SOMMA.PIÙ.SE": "SUMIFS",
		"CONTA.SE": "COUNTIF", "CONTA.PIÙ.SE": "COUNTIFS",
		"SE": "IF", "PIÙ.SE": "IFS", "SE.ERRORE": "IFERROR", "SE.NON.DISP": "IFNA",
		"E": "AND", "O": "OR", "NON": "NOT", "VERO": "TRUE", "FALSO": "FALSE",
		"VAL.VUOTO": "ISBLANK", "VAL.NUMERO": "ISNUMBER", "VAL.TESTO": "ISTEXT",
		"VAL.LOGICO": "ISLOGICAL", "VAL.ERRORE": "ISERROR",
		"VAL.NON.DISP": "ISNA", "VAL.PARI": "ISEVEN", "VAL.DISPARI": "ISODD",
		"SOMMA.PRODOTTO": "SUMPRODUCT", "ARROTONDA": "ROUND",
		"ARROTONDA.PER.ECC": "ROUNDUP", "ARROTONDA.PER.DIF": "ROUNDDOWN",
		"INT": "INT", "TRONCA": "TRUNC", "RESTO": "MOD", "POTENZA": "POWER",
		"RADQ": "SQRT", "SEGNO": "SIGN", "PRODOTTO": "PRODUCT",
		"SUBTOTALE": "SUBTOTAL", "CERCA.VERT": "VLOOKUP",
		"CERCA.ORIZZ": "HLOOKUP", "CERCA.X": "XLOOKUP",
		"CONFRONTA": "MATCH", "SCEGLI": "CHOOSE", "RIGA": "ROW",
		"COLONNA": "COLUMN", "RIGHE": "ROWS", "COLONNE": "COLUMNS",
		"SCARTO": "OFFSET", "INDIRETTO": "INDIRECT", "INDIRIZZO": "ADDRESS",
		"LUNGHEZZA": "LEN", "SINISTRA": "LEFT", "DESTRA": "RIGHT",
		"STRINGA.ESTRAI": "MID", "TROVA": "FIND", "RICERCA": "SEARCH",
		"SOSTITUISCI": "SUBSTITUTE", "RIMPIAZZA": "REPLACE",
		"ANNULLA.SPAZI": "TRIM", "LIBERA": "CLEAN", "MAIUSC": "UPPER",
		"MINUSC": "LOWER", "MAIUSC.INIZ": "PROPER", "CONCATENA": "CONCATENATE",
		"CONCAT": "CONCAT", "TESTO.UNISCI": "TEXTJOIN", "RIPETI": "REPT",
		"IDENTICO": "EXACT", "CODICE": "CODE", "VALORE": "VALUE",
		"NUMERO.VALORE": "NUMBERVALUE", "DATA": "DATE", "ORARIO": "TIME",
		"ANNO": "YEAR", "MESE": "MONTH", "GIORNO": "DAY", "ORA": "HOUR",
		"MINUTO": "MINUTE", "SECONDO": "SECOND", "OGGI": "TODAY",
		"ADESSO": "NOW", "GIORNI": "DAYS", "GIORNO.SETTIMANA": "WEEKDAY",
		"GIORNO.LAVORATIVO":     "WORKDAY",
		"GIORNI.LAVORATIVI.TOT": "NETWORKDAYS", "DATA.MESE": "EDATE",
		"FINE.MESE": "EOMONTH", "DATA.DIFF": "DATEDIF", "RATA": "PMT",
		"VAL.FUT": "FV", "VAL.ATTUALE": "PV", "NUM.RATE": "NPER",
		"TASSO": "RATE", "VAN": "NPV", "TIR.COST": "IRR",
		"CASUALE": "RAND", "CASUALE.TRA": "RANDBETWEEN",
		"MEDIA.SE": "AVERAGEIF", "MEDIA.PIÙ.SE": "AVERAGEIFS",
		"MIN.PIÙ.SE": "MINIFS", "MAX.PIÙ.SE": "MAXIFS", "GRANDE": "LARGE",
		"PICCOLO": "SMALL", "RANGO.EQ": "RANK.EQ", "RANGO.MEDIA": "RANK.AVG",
		"MODA.SING": "MODE.SNGL", "MODA.MULT": "MODE.MULT",
		"ARROTONDA.MULTIPLO": "MROUND", "M.C.D": "GCD", "M.C.M": "LCM",
		"FATTORIALE": "FACT", "CONFRONTA.X": "XMATCH",
		"GIORNI.360": "DAYS360", "NUM.SETTIMANA": "WEEKNUM",
		"NUM.SETTIMANA.ISO": "ISOWEEKNUM", "DATA.VALORE": "DATEVALUE",
		"ORARIO.VALORE": "TIMEVALUE", "FRAZIONE.ANNO": "YEARFRAC",
		"GIORNI.LAVORATIVI.TOT.INTL": "NETWORKDAYS.INTL",
		"GIORNO.LAVORATIVO.INTL":     "WORKDAY.INTL",
		"NON.TESTO":                  "ISNONTEXT", "TIPO": "TYPE",
		"TIPO.ERRORE": "ERROR.TYPE", "NON.DISP": "NA",
		"UNICARATTERE": "UNICHAR", "EFFETTIVO": "EFFECT",
		"SEQUENZA": "SEQUENCE", "MATRICE.CASUALE": "RANDARRAY",
		"ORDINA": "SORT", "ORDINA.PER": "SORTBY", "UNICI": "UNIQUE",
		"IMPILA.ORIZZ": "HSTACK", "IMPILA.VERT": "VSTACK", "PRENDI": "TAKE",
		"SCARTA": "DROP", "ESPANDI": "EXPAND", "SCEGLI.COL": "CHOOSECOLS",
		"SCEGLI.RIGHE": "CHOOSEROWS", "DIVIDI.TESTO": "TEXTSPLIT",
		"TESTO.PRIMA": "TEXTBEFORE", "TESTO.DOPO": "TEXTAFTER",
		"PER.RIGA": "BYROW", "PER.COLONNA": "BYCOL", "RIDUCI": "REDUCE",
	}
}

func aliasesPT() map[string]string {
	return map[string]string{
		"SOMA": "SUM", "MÉDIA": "AVERAGE", "CONT.NÚM": "COUNT",
		"CONT.VALORES": "COUNTA", "CONTAR.VAZIO": "COUNTBLANK",
		"SOMASE": "SUMIF", "SOMASES": "SUMIFS", "CONT.SE": "COUNTIF",
		"CONT.SES": "COUNTIFS", "SE": "IF", "SE.S": "IFS",
		"SEERRO": "IFERROR", "SE.NÃO.DISP": "IFNA", "E": "AND", "OU": "OR",
		"NÃO": "NOT", "VERDADEIRO": "TRUE", "FALSO": "FALSE",
		"ÉCÉL.VAZIA": "ISBLANK", "ÉNÚM": "ISNUMBER", "ÉTEXTO": "ISTEXT",
		"ÉLÓGICO": "ISLOGICAL", "ÉERRO": "ISERROR", "É.NÃO.DISP": "ISNA",
		"ÉPAR": "ISEVEN", "ÉÍMPAR": "ISODD", "SOMARPRODUTO": "SUMPRODUCT",
		"ARRED": "ROUND", "ARREDONDAR.PARA.CIMA": "ROUNDUP",
		"ARREDONDAR.PARA.BAIXO": "ROUNDDOWN", "INT": "INT", "TRUNCAR": "TRUNC",
		"MOD": "MOD", "POTÊNCIA": "POWER", "RAIZ": "SQRT", "SINAL": "SIGN",
		"MULT": "PRODUCT", "SUBTOTAL": "SUBTOTAL", "PROCV": "VLOOKUP",
		"PROCH": "HLOOKUP", "PROCX": "XLOOKUP", "CORRESP": "MATCH",
		"ESCOLHER": "CHOOSE", "LIN": "ROW", "COL": "COLUMN", "LINHAS": "ROWS",
		"COLUNAS": "COLUMNS", "DESLOC": "OFFSET", "INDIRETO": "INDIRECT",
		"ENDEREÇO": "ADDRESS", "NÚM.CARACT": "LEN", "ESQUERDA": "LEFT",
		"DIREITA": "RIGHT", "EXT.TEXTO": "MID", "LOCALIZAR": "FIND",
		"PROCURAR": "SEARCH", "SUBSTITUIR": "SUBSTITUTE", "ARRUMAR": "TRIM",
		"LIMPAR": "CLEAN", "MAIÚSCULA": "UPPER", "MINÚSCULA": "LOWER",
		"PRI.MAIÚSCULA": "PROPER", "CONCATENAR": "CONCATENATE",
		"CONCAT": "CONCAT", "UNIRTEXTO": "TEXTJOIN", "REPT": "REPT",
		"EXATO": "EXACT", "CARACT": "CHAR", "CÓDIGO": "CODE",
		"VALOR": "VALUE", "VALOR.NÚM": "NUMBERVALUE", "DATA": "DATE",
		"TEMPO": "TIME", "ANO": "YEAR", "MÊS": "MONTH", "DIA": "DAY",
		"HORA": "HOUR", "MINUTO": "MINUTE", "SEGUNDO": "SECOND",
		"HOJE": "TODAY", "AGORA": "NOW", "DIAS": "DAYS",
		"DIA.DA.SEMANA": "WEEKDAY", "DIA.TRABALHO": "WORKDAY",
		"DIATRABALHOTOTAL": "NETWORKDAYS", "DATA.MÊS": "EDATE",
		"FIMMÊS": "EOMONTH", "DATADIF": "DATEDIF", "PGTO": "PMT", "VF": "FV",
		"VP": "PV", "NPER": "NPER", "TAXA": "RATE", "VPL": "NPV", "TIR": "IRR",
		"ALEATÓRIO": "RAND", "ALEATÓRIOENTRE": "RANDBETWEEN",
		"MÉDIASE": "AVERAGEIF", "MÉDIASES": "AVERAGEIFS",
		"MÍNIMOSES": "MINIFS", "MÁXIMOSES": "MAXIFS", "MAIOR": "LARGE",
		"MENOR": "SMALL", "ORDEM.EQ": "RANK.EQ", "ORDEM.MÉDIA": "RANK.AVG",
		"MODO.SIMPLES": "MODE.SNGL", "MODO.MÚLTIPLO": "MODE.MULT",
		"TETO": "CEILING", "TETO.MAT": "CEILING.MATH", "MÍNIMO.MÚLTIPLO": "MROUND",
		"MDC": "GCD", "MMC": "LCM", "FATORIAL": "FACT", "CORRESPX": "XMATCH",
		"DIAS360": "DAYS360", "NÚMSEMANA": "WEEKNUM",
		"NÚMSEMANAISO": "ISOWEEKNUM", "DATA.VALOR": "DATEVALUE",
		"VALOR.HORA": "TIMEVALUE", "FRAÇÃO.ANO": "YEARFRAC",
		"DIATRABALHOTOTAL.INTL": "NETWORKDAYS.INTL",
		"DIA.TRABALHO.INTL":     "WORKDAY.INTL", "ÉNÃO.TEXTO": "ISNONTEXT",
		"TIPO": "TYPE", "TIPO.ERRO": "ERROR.TYPE", "NÃO.DISP": "NA",
		"UNICARACT": "UNICHAR", "EFETIVA": "EFFECT", "SEQUÊNCIA": "SEQUENCE",
		"MATRIZALEATÓRIA": "RANDARRAY", "CLASSIFICAR": "SORT",
		"CLASSIFICARPOR": "SORTBY", "ÚNICO": "UNIQUE",
		"EMPILHAR.H": "HSTACK", "EMPILHAR.V": "VSTACK", "PEVAR": "TAKE",
		"DESCARTAR": "DROP", "EXPANDIR": "EXPAND", "ESCOLHERCOLS": "CHOOSECOLS",
		"ESCOLHERLINHAS": "CHOOSEROWS", "DIVIDIRTEXTO": "TEXTSPLIT",
		"TEXTOANTES": "TEXTBEFORE", "TEXTODEPOIS": "TEXTAFTER",
		"REDUZIR": "REDUCE",
	}
}

func aliasesNL() map[string]string {
	return map[string]string{
		"SOM": "SUM", "GEMIDDELDE": "AVERAGE", "AANTAL": "COUNT",
		"AANTALARG": "COUNTA", "AANTAL.LEGE.CELLEN": "COUNTBLANK",
		"SOM.ALS": "SUMIF", "SOMMEN.ALS": "SUMIFS", "AANTAL.ALS": "COUNTIF",
		"AANTALLEN.ALS": "COUNTIFS", "ALS": "IF", "ALS.VOORWAARDEN": "IFS",
		"ALS.FOUT": "IFERROR", "ALS.NIET.BESCHIKBAAR": "IFNA", "EN": "AND",
		"OF": "OR", "NIET": "NOT", "WAAR": "TRUE", "ONWAAR": "FALSE",
		"IS.LEEG": "ISBLANK", "IS.TAL": "ISNUMBER", "IS.TEKST": "ISTEXT",
		"IS.LOGISCH": "ISLOGICAL", "IS.FOUT": "ISERROR",
		"IS.NIET.BESCHIKBAAR": "ISNA", "IS.EVEN": "ISEVEN",
		"IS.ONEVEN": "ISODD", "SOMPRODUCT": "SUMPRODUCT",
		"AFRONDEN": "ROUND", "AFRONDEN.BOVEN": "ROUNDUP",
		"AFRONDEN.BENEDEN": "ROUNDDOWN", "GEHEEL": "INT", "MOD": "MOD",
		"MACHT": "POWER", "WORTEL": "SQRT", "TEKEN": "SIGN",
		"PRODUCT": "PRODUCT", "SUBTOTAAL": "SUBTOTAL", "VERT.ZOEKEN": "VLOOKUP",
		"HORIZ.ZOEKEN": "HLOOKUP", "X.ZOEKEN": "XLOOKUP",
		"VERGELIJKEN": "MATCH", "KIEZEN": "CHOOSE", "RIJ": "ROW",
		"KOLOM": "COLUMN", "RIJEN": "ROWS", "KOLOMMEN": "COLUMNS",
		"VERSCHUIVING": "OFFSET", "INDIRECT": "INDIRECT", "ADRES": "ADDRESS",
		"LENGTE": "LEN", "LINKS": "LEFT", "RECHTS": "RIGHT", "DEEL": "MID",
		"VIND.ALLES": "FIND", "ZOEKEN": "SEARCH", "SUBSTITUEREN": "SUBSTITUTE",
		"VERVANGEN": "REPLACE", "SPATIES.WISSEN": "TRIM", "SCHOON": "CLEAN",
		"HOOFDLETTERS": "UPPER", "KLEINE.LETTERS": "LOWER",
		"BEGINLETTERS": "PROPER", "TEKST.SAMENVOEGEN": "CONCATENATE",
		"CONCAT": "CONCAT", "TEKST.COMBINEREN": "TEXTJOIN", "HERHALEN": "REPT",
		"GELIJK": "EXACT", "CODE": "CODE", "WAARDE": "VALUE",
		"GETALWAARDE": "NUMBERVALUE", "DATUM": "DATE", "TIJD": "TIME",
		"JAAR": "YEAR", "MAAND": "MONTH", "DAG": "DAY", "UUR": "HOUR",
		"MINUUT": "MINUTE", "SECONDE": "SECOND", "VANDAAG": "TODAY", "NU": "NOW",
		"DAGEN": "DAYS", "WEEKDAG": "WEEKDAY", "WERKDAG": "WORKDAY",
		"NETTO.WERKDAGEN": "NETWORKDAYS", "DAGEN360": "DAYS360",
		"ASELECT": "RAND", "ASELECT.TUSSEN": "RANDBETWEEN",
		"GEMIDDELDE.ALS":             "AVERAGEIF",
		"GEMIDDELDE.ALS.VOORWAARDEN": "AVERAGEIFS",
		"MIN.ALS.VOORWAARDEN":        "MINIFS",
		"MAX.ALS.VOORWAARDEN":        "MAXIFS", "GROOTSTE": "LARGE",
		"KLEINSTE": "SMALL", "RANG.EQ": "RANK.EQ", "RANG.GEMIDDELDE": "RANK.AVG",
		"MODUS.EENVOUDIG": "MODE.SNGL", "MODUS.VEELVOUDIG": "MODE.MULT",
		"AFRONDEN.NAR.BOVEN": "CEILING", "AFRONDEN.NAR.BENEDEN": "FLOOR",
		"AFRONDEN.OP.VEELVOUD": "MROUND", "GGD": "GCD", "KGV": "LCM",
		"FACT": "FACT", "X.VERGELIJKEN": "XMATCH", "DAGEN.360": "DAYS360",
		"WEEKNUM": "WEEKNUM", "ISOWEEKNUM": "ISOWEEKNUM",
		"DATUMWAARDE": "DATEVALUE", "TIJDWAARDE": "TIMEVALUE",
		"JAAR.DEEL": "YEARFRAC", "NETTO.WERKDAGEN.INTL": "NETWORKDAYS.INTL",
		"WERKDAG.INTL": "WORKDAY.INTL", "IS.GEEN.TEKST": "ISNONTEXT",
		"TYPE": "TYPE", "FOUT.TYPE": "ERROR.TYPE", "NIET.BESCHIKBAAR": "NA",
		"UNICODE": "UNICODE", "EFFECTIEF": "EFFECT", "REEKS": "SEQUENCE",
		"RANDARRAY": "RANDARRAY", "SORT": "SORT", "SORTBY": "SORTBY",
		"UNIEK": "UNIQUE", "HSTACK": "HSTACK", "VSTACK": "VSTACK",
		"TAKE": "TAKE", "DROP": "DROP", "EXPAND": "EXPAND",
		"CHOOSECOLS": "CHOOSECOLS", "CHOOSEROWS": "CHOOSEROWS",
		"TEXTSPLIT": "TEXTSPLIT", "TEXTBEFORE": "TEXTBEFORE",
		"TEXTAFTER": "TEXTAFTER", "BYROW": "BYROW", "BYCOL": "BYCOL",
		"REDUCE": "REDUCE",
	}
}

// Sample input locales. Zero-valued fields are filled by WithDefaults.
var (
	InputEN = InputLocale{
		Decimal: '.', Thousands: ',', ArgSep: ',', ArrayColSep: ',', ArrayRowSep: ';',
		CurrencySymbol: "$", CaseLocale: "en-US",
		DateOrder: DateOrderMDY, DateSep: '/', TimeSep: ':', Locale: English,
	}
	InputDE = InputLocale{
		Decimal: ',', Thousands: '.', ArgSep: ';', ArrayColSep: '\\', ArrayRowSep: ';',
		CurrencySymbol: "€", CaseLocale: "de-DE",
		DateOrder: DateOrderDMY, DateSep: '.', TimeSep: ':', Locale: German,
		FuncAliases: aliasesDE(), ErrorAliases: errorAliasesDE(),
	}
	InputFR = InputLocale{
		Decimal: ',', Thousands: ' ', ArgSep: ';', ArrayColSep: '\\', ArrayRowSep: ';',
		CurrencySymbol: "€", CaseLocale: "fr-FR",
		DateOrder: DateOrderDMY, DateSep: '/', TimeSep: ':', Locale: French,
		FuncAliases: aliasesFR(), ErrorAliases: errorAliasesFR(),
	}
	InputES = InputLocale{
		Decimal: ',', Thousands: '.', ArgSep: ';', ArrayColSep: '\\', ArrayRowSep: ';',
		CurrencySymbol: "€", CaseLocale: "es-ES",
		DateOrder: DateOrderDMY, DateSep: '/', TimeSep: ':', Locale: Spanish,
		FuncAliases: aliasesES(), ErrorAliases: errorAliasesES(),
	}
	InputIT = InputLocale{
		Decimal: ',', Thousands: '.', ArgSep: ';', ArrayColSep: '\\', ArrayRowSep: ';',
		CurrencySymbol: "€", CaseLocale: "it-IT",
		DateOrder: DateOrderDMY, DateSep: '/', TimeSep: ':', Locale: Italian,
		FuncAliases: aliasesIT(), ErrorAliases: errorAliasesIT(),
	}
	InputPT = InputLocale{
		Decimal: ',', Thousands: '.', ArgSep: ';', ArrayColSep: '\\', ArrayRowSep: ';',
		CurrencySymbol: "R$", CaseLocale: "pt-BR",
		DateOrder: DateOrderDMY, DateSep: '/', TimeSep: ':', Locale: Portuguese,
		FuncAliases: aliasesPT(), ErrorAliases: errorAliasesPT(),
	}
	InputNL = InputLocale{
		Decimal: ',', Thousands: '.', ArgSep: ';', ArrayColSep: '\\', ArrayRowSep: ';',
		CurrencySymbol: "€", CaseLocale: "nl-NL",
		DateOrder: DateOrderDMY, DateSep: '-', TimeSep: ':', Locale: Dutch,
		FuncAliases: aliasesNL(), ErrorAliases: errorAliasesNL(),
	}
)

// WithDefaults fills zero-valued separators/locale fields with canonical
// en-US values, selecting localized argument/array separators when the
// decimal separator is a comma.
func (l InputLocale) WithDefaults() InputLocale {
	if l.Decimal == 0 {
		l.Decimal = '.'
	}
	if l.Thousands == 0 {
		if l.Decimal == ',' {
			l.Thousands = '.'
		} else {
			l.Thousands = ','
		}
	}
	if l.ArgSep == 0 {
		if l.Decimal == ',' {
			l.ArgSep = ';'
		} else {
			l.ArgSep = ','
		}
	}
	if l.ArrayColSep == 0 {
		if l.ArgSep == ';' {
			l.ArrayColSep = '\\'
		} else {
			l.ArrayColSep = ','
		}
	}
	if l.ArrayRowSep == 0 {
		l.ArrayRowSep = ';'
	}
	if l.CaseLocale == "" {
		l.CaseLocale = "en-US"
	}
	if l.DateOrder > DateOrderYMD {
		l.DateOrder = DateOrderMDY
	}
	if l.DateSep == 0 {
		l.DateSep = '/'
	}
	if l.TimeSep == 0 {
		l.TimeSep = ':'
	}
	l.Locale = l.Locale.withDefaults()
	return l
}

// Calendar selects the calendar system used to render date/time serials.
type Calendar uint8

const (
	// CalendarGregorian is the default Gregorian calendar.
	CalendarGregorian Calendar = iota
	// CalendarHijri renders dates in the arithmetic Islamic (Hijri) calendar.
	CalendarHijri
	// CalendarThai renders Gregorian dates with the Buddhist year (+543) and
	// Thai month/weekday names.
	CalendarThai
	// CalendarJapanese renders Gregorian dates with Japanese era tokens.
	CalendarJapanese
	// CalendarTaiwan renders Gregorian dates with the ROC (Minguo) year
	// (Gregorian year - 1911).
	CalendarTaiwan
	// CalendarKorean renders Gregorian dates with the Tangun/Dangi year
	// (Gregorian year + 2333).
	CalendarKorean
	// CalendarHebrew renders dates in the arithmetic Hebrew calendar.
	CalendarHebrew
)

// Locale supplies localized names for date/time rendering. Zero-valued fields
// fall back to English.
type Locale struct {
	Months       [12]string
	MonthsAbbr   [12]string
	Weekdays     [7]string
	WeekdaysAbbr [7]string
	AM           string
	PM           string
	// CJK enables the CJK `aaa`/`aaaa` weekday tokens for this locale.
	CJK bool
	// Calendar selects a non-Gregorian calendar; zero is Gregorian.
	Calendar Calendar
}

// English is the default locale.
var English = Locale{
	Months:       [...]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	MonthsAbbr:   [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	Weekdays:     [...]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
	WeekdaysAbbr: [...]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
	AM:           "AM",
	PM:           "PM",
}

// German locale names.
var German = Locale{
	Months:       [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"},
	MonthsAbbr:   [...]string{"Jan", "Feb", "Mär", "Apr", "Mai", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dez"},
	Weekdays:     [...]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"},
	WeekdaysAbbr: [...]string{"So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"},
	AM:           "AM",
	PM:           "PM",
}

// French locale names.
var French = Locale{
	Months:       [...]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"},
	MonthsAbbr:   [...]string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."},
	Weekdays:     [...]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"},
	WeekdaysAbbr: [...]string{"dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."},
	AM:           "AM",
	PM:           "PM",
}

// Spanish locale names.
var Spanish = Locale{
	Months:       [...]string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"},
	MonthsAbbr:   [...]string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"},
	Weekdays:     [...]string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"},
	WeekdaysAbbr: [...]string{"dom", "lun", "mar", "mié", "jue", "vie", "sáb"},
	AM:           "AM",
	PM:           "PM",
}

// Italian locale names.
var Italian = Locale{
	Months:       [...]string{"gennaio", "febbraio", "marzo", "aprile", "maggio", "giugno", "luglio", "agosto", "settembre", "ottobre", "novembre", "dicembre"},
	MonthsAbbr:   [...]string{"gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"},
	Weekdays:     [...]string{"domenica", "lunedì", "martedì", "mercoledì", "giovedì", "venerdì", "sabato"},
	WeekdaysAbbr: [...]string{"dom", "lun", "mar", "mer", "gio", "ven", "sab"},
	AM:           "AM",
	PM:           "PM",
}

// Portuguese locale names (pt-BR).
var Portuguese = Locale{
	Months:       [...]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"},
	MonthsAbbr:   [...]string{"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"},
	Weekdays:     [...]string{"domingo", "segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado"},
	WeekdaysAbbr: [...]string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"},
	AM:           "AM",
	PM:           "PM",
}

// Dutch locale names.
var Dutch = Locale{
	Months:       [...]string{"januari", "februari", "maart", "april", "mei", "juni", "juli", "augustus", "september", "oktober", "november", "december"},
	MonthsAbbr:   [...]string{"jan", "feb", "mrt", "apr", "mei", "jun", "jul", "aug", "sep", "okt", "nov", "dec"},
	Weekdays:     [...]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"},
	WeekdaysAbbr: [...]string{"zo", "ma", "di", "wo", "do", "vr", "za"},
	AM:           "AM",
	PM:           "PM",
}

// Russian locale names.
var Russian = Locale{
	Months:       [...]string{"январь", "февраль", "март", "апрель", "май", "июнь", "июль", "август", "сентябрь", "октябрь", "ноябрь", "декабрь"},
	MonthsAbbr:   [...]string{"янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"},
	Weekdays:     [...]string{"воскресенье", "понедельник", "вторник", "среда", "четверг", "пятница", "суббота"},
	WeekdaysAbbr: [...]string{"вс", "пн", "вт", "ср", "чт", "пт", "сб"},
	AM:           "AM",
	PM:           "PM",
}

// Ukrainian locale names.
var Ukrainian = Locale{
	Months:       [...]string{"січень", "лютий", "березень", "квітень", "травень", "червень", "липень", "серпень", "вересень", "жовтень", "листопад", "грудень"},
	MonthsAbbr:   [...]string{"січ", "лют", "бер", "кві", "тра", "чер", "лип", "сер", "вер", "жов", "лис", "гру"},
	Weekdays:     [...]string{"неділя", "понеділок", "вівторок", "середа", "четвер", "пʼятниця", "субота"},
	WeekdaysAbbr: [...]string{"нд", "пн", "вт", "ср", "чт", "пт", "сб"},
	AM:           "AM",
	PM:           "PM",
}

// Polish locale names.
var Polish = Locale{
	Months:       [...]string{"styczeń", "luty", "marzec", "kwiecień", "maj", "czerwiec", "lipiec", "sierpień", "wrzesień", "październik", "listopad", "grudzień"},
	MonthsAbbr:   [...]string{"sty", "lut", "mar", "kwi", "maj", "cze", "lip", "sie", "wrz", "paź", "lis", "gru"},
	Weekdays:     [...]string{"niedziela", "poniedziałek", "wtorek", "środa", "czwartek", "piątek", "sobota"},
	WeekdaysAbbr: [...]string{"niedz", "pon", "wt", "śr", "czw", "pt", "sob"},
	AM:           "AM",
	PM:           "PM",
}

// Turkish locale names.
var Turkish = Locale{
	Months:       [...]string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"},
	MonthsAbbr:   [...]string{"Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara"},
	Weekdays:     [...]string{"Pazar", "Pazartesi", "Salı", "Çarşamba", "Perşembe", "Cuma", "Cumartesi"},
	WeekdaysAbbr: [...]string{"Paz", "Pzt", "Sal", "Çar", "Per", "Cum", "Cmt"},
	AM:           "ÖÖ",
	PM:           "ÖS",
}

// Swedish locale names.
var Swedish = Locale{
	Months:       [...]string{"januari", "februari", "mars", "april", "maj", "juni", "juli", "augusti", "september", "oktober", "november", "december"},
	MonthsAbbr:   [...]string{"jan", "feb", "mar", "apr", "maj", "jun", "jul", "aug", "sep", "okt", "nov", "dec"},
	Weekdays:     [...]string{"söndag", "måndag", "tisdag", "onsdag", "torsdag", "fredag", "lördag"},
	WeekdaysAbbr: [...]string{"sön", "mån", "tis", "ons", "tor", "fre", "lör"},
	AM:           "AM",
	PM:           "PM",
}

// Norwegian locale names (Bokmål).
var Norwegian = Locale{
	Months:       [...]string{"januar", "februar", "mars", "april", "mai", "juni", "juli", "august", "september", "oktober", "november", "desember"},
	MonthsAbbr:   [...]string{"jan", "feb", "mar", "apr", "mai", "jun", "jul", "aug", "sep", "okt", "nov", "des"},
	Weekdays:     [...]string{"søndag", "mandag", "tirsdag", "onsdag", "torsdag", "fredag", "lørdag"},
	WeekdaysAbbr: [...]string{"søn", "man", "tir", "ons", "tor", "fre", "lør"},
	AM:           "AM",
	PM:           "PM",
}

// Danish locale names.
var Danish = Locale{
	Months:       [...]string{"januar", "februar", "marts", "april", "maj", "juni", "juli", "august", "september", "oktober", "november", "december"},
	MonthsAbbr:   [...]string{"jan", "feb", "mar", "apr", "maj", "jun", "jul", "aug", "sep", "okt", "nov", "dec"},
	Weekdays:     [...]string{"søndag", "mandag", "tirsdag", "onsdag", "torsdag", "fredag", "lørdag"},
	WeekdaysAbbr: [...]string{"søn", "man", "tir", "ons", "tor", "fre", "lør"},
	AM:           "AM",
	PM:           "PM",
}

// Finnish locale names.
var Finnish = Locale{
	Months:       [...]string{"tammikuu", "helmikuu", "maaliskuu", "huhtikuu", "toukokuu", "kesäkuu", "heinäkuu", "elokuu", "syyskuu", "lokakuu", "marraskuu", "joulukuu"},
	MonthsAbbr:   [...]string{"tammi", "helmi", "maalis", "huhti", "touko", "kesä", "heinä", "elo", "syys", "loka", "marras", "joulu"},
	Weekdays:     [...]string{"sunnuntai", "maanantai", "tiistai", "keskiviikko", "torstai", "perjantai", "lauantai"},
	WeekdaysAbbr: [...]string{"su", "ma", "ti", "ke", "to", "pe", "la"},
	AM:           "AM",
	PM:           "PM",
}

// Czech locale names.
var Czech = Locale{
	Months:       [...]string{"leden", "únor", "březen", "duben", "květen", "červen", "červenec", "srpen", "září", "říjen", "listopad", "prosinec"},
	MonthsAbbr:   [...]string{"led", "úno", "bře", "dub", "kvě", "čvn", "čvc", "srp", "zář", "říj", "lis", "pro"},
	Weekdays:     [...]string{"neděle", "pondělí", "úterý", "středa", "čtvrtek", "pátek", "sobota"},
	WeekdaysAbbr: [...]string{"ne", "po", "út", "st", "čt", "pá", "so"},
	AM:           "AM",
	PM:           "PM",
}

// Greek locale names.
var Greek = Locale{
	Months:       [...]string{"Ιανουάριος", "Φεβρουάριος", "Μάρτιος", "Απρίλιος", "Μάιος", "Ιούνιος", "Ιούλιος", "Αύγουστος", "Σεπτέμβριος", "Οκτώβριος", "Νοέμβριος", "Δεκέμβριος"},
	MonthsAbbr:   [...]string{"Ιαν", "Φεβ", "Μάρ", "Απρ", "Μάι", "Ιούν", "Ιούλ", "Αύγ", "Σεπ", "Οκτ", "Νοέ", "Δεκ"},
	Weekdays:     [...]string{"Κυριακή", "Δευτέρα", "Τρίτη", "Τετάρτη", "Πέμπτη", "Παρασκευή", "Σάββατο"},
	WeekdaysAbbr: [...]string{"Κυρ", "Δευ", "Τρί", "Τετ", "Πέμ", "Παρ", "Σάβ"},
	AM:           "π.μ.",
	PM:           "μ.μ.",
}

// Hebrew locale names (Gregorian month names for the base locale table).
var Hebrew = Locale{
	Months:       [...]string{"ינואר", "פברואר", "מרץ", "אפריל", "מאי", "יוני", "יולי", "אוגוסט", "ספטמבר", "אוקטובר", "נובמבר", "דצמבר"},
	MonthsAbbr:   [...]string{"ינו", "פבר", "מרץ", "אפר", "מאי", "יונ", "יול", "אוג", "ספט", "אוק", "נוב", "דצמ"},
	Weekdays:     [...]string{"יום ראשון", "יום שני", "יום שלישי", "יום רביעי", "יום חמישי", "יום שישי", "שבת"},
	WeekdaysAbbr: [...]string{"א׳", "ב׳", "ג׳", "ד׳", "ה׳", "ו׳", "ש׳"},
	AM:           "לפנה״צ",
	PM:           "אחה״צ",
}

// Arabic locale names (Gregorian month names; Hijri names are handled by the
// Hijri calendar renderer).
var Arabic = Locale{
	Months:       [...]string{"يناير", "فبراير", "مارس", "أبريل", "مايو", "يونيو", "يوليو", "أغسطس", "سبتمبر", "أكتوبر", "نوفمبر", "ديسمبر"},
	MonthsAbbr:   [...]string{"ينا", "فبر", "مار", "أبر", "ماي", "يون", "يول", "أغس", "سبت", "أكت", "نوف", "ديس"},
	Weekdays:     [...]string{"الأحد", "الاثنين", "الثلاثاء", "الأربعاء", "الخميس", "الجمعة", "السبت"},
	WeekdaysAbbr: [...]string{"أحد", "اثنين", "ثلاثاء", "أربعاء", "خميس", "جمعة", "سبت"},
	AM:           "ص",
	PM:           "م",
}

// Hungarian locale names.
var Hungarian = Locale{
	Months:       [...]string{"január", "február", "március", "április", "május", "június", "július", "augusztus", "szeptember", "október", "november", "december"},
	MonthsAbbr:   [...]string{"jan", "febr", "márc", "ápr", "máj", "jún", "júl", "aug", "szept", "okt", "nov", "dec"},
	Weekdays:     [...]string{"vasárnap", "hétfő", "kedd", "szerda", "csütörtök", "péntek", "szombat"},
	WeekdaysAbbr: [...]string{"vas", "hét", "ke", "sze", "csü", "pén", "szo"},
	AM:           "AM",
	PM:           "PM",
}

// Romanian locale names.
var Romanian = Locale{
	Months:       [...]string{"ianuarie", "februarie", "martie", "aprilie", "mai", "iunie", "iulie", "august", "septembrie", "octombrie", "noiembrie", "decembrie"},
	MonthsAbbr:   [...]string{"ian", "feb", "mar", "apr", "mai", "iun", "iul", "aug", "sep", "oct", "nov", "dec"},
	Weekdays:     [...]string{"duminică", "luni", "marți", "miercuri", "joi", "vineri", "sâmbătă"},
	WeekdaysAbbr: [...]string{"dum", "lun", "mar", "mie", "joi", "vin", "sâm"},
	AM:           "AM",
	PM:           "PM",
}

// Indonesian locale names.
var Indonesian = Locale{
	Months:       [...]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"},
	MonthsAbbr:   [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"},
	Weekdays:     [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"},
	WeekdaysAbbr: [...]string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"},
	AM:           "AM",
	PM:           "PM",
}

// Vietnamese locale names.
var Vietnamese = Locale{
	Months:       [...]string{"tháng 1", "tháng 2", "tháng 3", "tháng 4", "tháng 5", "tháng 6", "tháng 7", "tháng 8", "tháng 9", "tháng 10", "tháng 11", "tháng 12"},
	MonthsAbbr:   [...]string{"thg 1", "thg 2", "thg 3", "thg 4", "thg 5", "thg 6", "thg 7", "thg 8", "thg 9", "thg 10", "thg 11", "thg 12"},
	Weekdays:     [...]string{"Chủ Nhật", "Thứ Hai", "Thứ Ba", "Thứ Tư", "Thứ Năm", "Thứ Sáu", "Thứ Bảy"},
	WeekdaysAbbr: [...]string{"CN", "T2", "T3", "T4", "T5", "T6", "T7"},
	AM:           "AM",
	PM:           "PM",
}

// Hindi locale names.
var Hindi = Locale{
	Months:       [...]string{"जनवरी", "फ़रवरी", "मार्च", "अप्रैल", "मई", "जून", "जुलाई", "अगस्त", "सितंबर", "अक्टूबर", "नवंबर", "दिसंबर"},
	MonthsAbbr:   [...]string{"जन", "फ़र", "मार्च", "अप्रै", "मई", "जून", "जुल", "अग", "सित", "अक्तू", "नव", "दिस"},
	Weekdays:     [...]string{"रविवार", "सोमवार", "मंगलवार", "बुधवार", "गुरुवार", "शुक्रवार", "शनिवार"},
	WeekdaysAbbr: [...]string{"रवि", "सोम", "मंगल", "बुध", "गुरु", "शुक्र", "शनि"},
	AM:           "AM",
	PM:           "PM",
}

// Japanese locale names including CJK weekday tokens.
var Japanese = Locale{
	Months:       [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	MonthsAbbr:   [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	Weekdays:     [...]string{"日曜日", "月曜日", "火曜日", "水曜日", "木曜日", "金曜日", "土曜日"},
	WeekdaysAbbr: [...]string{"日", "月", "火", "水", "木", "金", "土"},
	AM:           "午前",
	PM:           "午後",
	CJK:          true,
}

// Chinese is the Simplified Chinese locale.
var Chinese = Locale{
	Months:       [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	MonthsAbbr:   [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	Weekdays:     [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"},
	WeekdaysAbbr: [...]string{"日", "一", "二", "三", "四", "五", "六"},
	AM:           "上午",
	PM:           "下午",
	CJK:          true,
}

// ChineseTraditional is the Traditional Chinese locale.
var ChineseTraditional = Locale{
	Months:       [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	MonthsAbbr:   [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	Weekdays:     [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"},
	WeekdaysAbbr: [...]string{"日", "一", "二", "三", "四", "五", "六"},
	AM:           "上午",
	PM:           "下午",
	CJK:          true,
}

// Korean is the Korean locale.
var Korean = Locale{
	Months:       [...]string{"1월", "2월", "3월", "4월", "5월", "6월", "7월", "8월", "9월", "10월", "11월", "12월"},
	MonthsAbbr:   [...]string{"1월", "2월", "3월", "4월", "5월", "6월", "7월", "8월", "9월", "10월", "11월", "12월"},
	Weekdays:     [...]string{"일요일", "월요일", "화요일", "수요일", "목요일", "금요일", "토요일"},
	WeekdaysAbbr: [...]string{"일", "월", "화", "수", "목", "금", "토"},
	AM:           "오전",
	PM:           "오후",
	CJK:          true,
}

// Thai is the Thai locale using the Buddhist calendar year (+543).
var Thai = Locale{
	Months:       [...]string{"มกราคม", "กุมภาพันธ์", "มีนาคม", "เมษายน", "พฤษภาคม", "มิถุนายน", "กรกฎาคม", "สิงหาคม", "กันยายน", "ตุลาคม", "พฤศจิกายน", "ธันวาคม"},
	MonthsAbbr:   [...]string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."},
	Weekdays:     [...]string{"อาทิตย์", "จันทร์", "อังคาร", "พุธ", "พฤหัสบดี", "ศุกร์", "เสาร์"},
	WeekdaysAbbr: [...]string{"อา.", "จ.", "อ.", "พ.", "พฤ.", "ศ.", "ส."},
	AM:           "AM",
	PM:           "PM",
	Calendar:     CalendarThai,
}

// Hijri is the transliterated Islamic (Hijri) calendar locale.
var Hijri = Locale{
	Months:       [...]string{"Muharram", "Safar", "Rabi al-awwal", "Rabi al-thani", "Jumada al-awwal", "Jumada al-thani", "Rajab", "Sha'ban", "Ramadan", "Shawwal", "Dhu al-Qi'dah", "Dhu al-Hijjah"},
	MonthsAbbr:   [...]string{"Muh", "Saf", "Rab I", "Rab II", "Jum I", "Jum II", "Raj", "Sha", "Ram", "Shaw", "Qid", "Hij"},
	Weekdays:     English.Weekdays,
	WeekdaysAbbr: English.WeekdaysAbbr,
	AM:           "AM",
	PM:           "PM",
	Calendar:     CalendarHijri,
}

func (l Locale) withDefaults() Locale {
	for i := range l.Months {
		if l.Months[i] == "" {
			l.Months[i] = English.Months[i]
		}
		if l.MonthsAbbr[i] == "" {
			l.MonthsAbbr[i] = English.MonthsAbbr[i]
		}
	}
	for i := range l.Weekdays {
		if l.Weekdays[i] == "" {
			l.Weekdays[i] = English.Weekdays[i]
		}
		if l.WeekdaysAbbr[i] == "" {
			l.WeekdaysAbbr[i] = English.WeekdaysAbbr[i]
		}
	}
	if l.AM == "" {
		l.AM = English.AM
	}
	if l.PM == "" {
		l.PM = English.PM
	}
	return l
}
