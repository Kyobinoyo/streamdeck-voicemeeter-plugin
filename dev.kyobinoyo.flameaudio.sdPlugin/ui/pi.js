// Shared by all property inspectors. Texts are English in the pages, translations are listed here.
const translations = {
  de: {
    "Macro": "Makro",
    "Number (0 to 79)": "Nummer (0 bis 79)",
    "No macros found. Enter the number by hand.": "Keine Makros gefunden. Trage die Nummer von Hand ein.",
    "Mode": "Modus",
    "Toggle (on/off)": "Umschalten (an/aus)",
    "Push (on while held)": "Taste (an, solange gedrückt)",
    "Name when off": "Name, wenn aus",
    "Name when on": "Name, wenn an",
    "Your own icon: select the state below the key preview above, then click the image to change it.": "Eigenes Icon: oben unter dem Tastenbild den Zustand wählen, dann das Bild anklicken und ändern.",
    "The names only appear while the title field above is empty.": "Die Namen erscheinen nur, wenn oben das Titelfeld leer ist.",
    "Please select": "Bitte wählen",
    "Unnamed": "Ohne Name",
    "No.": "Nr.",
    "Enter a number by hand …": "Nummer von Hand eintragen …",
    "Channel": "Kanal",
    "No channels found. Is VoiceMeeter running?": "Keine Kanäle gefunden. Läuft VoiceMeeter?",
    "Toggle (muted/audible)": "Umschalten (stumm/hörbar)",
    "Push-to-talk (audible while held)": "Push-to-Talk (hörbar, solange gedrückt)",
    "Always mute": "Immer stummschalten",
    "Always unmute": "Immer hörbar schalten",
    "Name when audible": "Name, wenn hörbar",
    "Name when muted": "Name, wenn stumm",
    "Louder": "Lauter",
    "Quieter": "Leiser",
    "Fixed value": "Fester Wert",
    "Value in dB (-60 to 12)": "Wert in dB (-60 bis 12)",
    "Step in dB": "Schritt in dB",
    "The key shows the name and the current volume below it while the title field above is empty.": "Die Taste zeigt den Namen und darunter die aktuelle Lautstärke, wenn oben das Titelfeld leer ist.",
    "Input": "Eingang",
    "Virtual input": "Virtueller Eingang",
    "Output": "Ausgang",
    "Trigger": "Auslösen",
    "Short press": "Kurzer Druck",
    "Long press": "Langer Druck",
    "The audio drops out briefly during the restart. In a multi action it always restarts at once.": "Beim Neustart setzt der Ton kurz aus. In einer Multi-Aktion wird immer sofort neu gestartet.",
  },
};
let dictionary = {};

const $ = id => document.getElementById(id);
const t = text => dictionary[text] ?? text;

// Translates the page into the language of the Stream Deck app.
function localize(info) {
  const language = JSON.parse(info).application.language;
  dictionary = translations[language] ?? {};
  document.documentElement.lang = translations[language] ? language : "en";
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) {
    const node = walker.currentNode, text = node.data.trim();
    if (text in dictionary) node.data = node.data.replace(text, () => dictionary[text]);
  }
}
