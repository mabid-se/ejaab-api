package config

// Values that are not secret and may change later. After a change, build and start
// the API again.

// WhatsAppNumber is our WhatsApp Business number: the country code and the number,
// digits only. This one is made up and belongs to nobody. Until it is replaced, phone
// verification is off. See docs/WHATSAPP_SETUP.md.
const WhatsAppNumber = "15555550100"

// LinkAddress is the first part of every one-time link. The token comes after it. The
// app opens this address, or ejaab-web shows where to download the app.
const LinkAddress = "https://ejaab.app/link/"
