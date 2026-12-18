// English titles of the elementary threats (BSI "Threats Catalogue –
// Elementary Threats"; G 0.47 translated by Grisma). Same as
// backend/internal/risiko ElementareEN; the German titles are authoritative.
export const ELEMENTARE_EN: Record<string, string> = {
  "G 0.1": "Fire",
  "G 0.2": "Unfavourable Climatic Conditions",
  "G 0.3": "Water",
  "G 0.4": "Pollution, Dust, Corrosion",
  "G 0.5": "Natural Disasters",
  "G 0.6": "Environmental Disasters",
  "G 0.7": "Major Events in the Environment",
  "G 0.8": "Failure or Disruption of the Power Supply",
  "G 0.9": "Failure or Disruption of Communication Networks",
  "G 0.10": "Failure or Disruption of Mains Supply",
  "G 0.11": "Failure or Disruption of Service Providers",
  "G 0.12": "Interfering Radiation",
  "G 0.13": "Intercepting Compromising Emissions",
  "G 0.14": "Interception of Information / Espionage",
  "G 0.15": "Eavesdropping",
  "G 0.16": "Theft of Devices, Storage Media and Documents",
  "G 0.17": "Loss of Devices, Storage Media and Documents",
  "G 0.18": "Bad Planning or Lack of Adaption",
  "G 0.19": "Disclosure of Sensitive Information",
  "G 0.20": "Information or Products from an Unreliable Source",
  "G 0.21": "Manipulation of Hardware or Software",
  "G 0.22": "Manipulation of Information",
  "G 0.23": "Unauthorised Access to IT Systems",
  "G 0.24": "Destruction of Devices or Storage Media",
  "G 0.25": "Failure of Devices or Systems",
  "G 0.26": "Malfunction of Devices or Systems",
  "G 0.27": "Lack of Resources",
  "G 0.28": "Software Vulnerabilities or Errors",
  "G 0.29": "Violation of Laws or Regulations",
  "G 0.30": "Unauthorised Use or Administration of Devices and Systems",
  "G 0.31": "Incorrect Use or Administration of Devices and Systems",
  "G 0.32": "Abuse of Authorisations",
  "G 0.33": "Absence of Personnel",
  "G 0.34": "Attack",
  "G 0.35": "Coercion, Extortion or Corruption",
  "G 0.36": "Identity Theft",
  "G 0.37": "Repudiation of Actions",
  "G 0.38": "Abuse of Personal Data",
  "G 0.39": "Malicious Software",
  "G 0.40": "Denial of Service",
  "G 0.41": "Sabotage",
  "G 0.42": "Social Engineering",
  "G 0.43": "Replaying Messages",
  "G 0.44": "Unauthorised Entry to Premises",
  "G 0.45": "Data Loss",
  "G 0.46": "Loss of Integrity of Sensitive Information",
  "G 0.47": "Harmful Side Effects of IT-Supported Attacks",
};

/** Display title of a threat: elementary threats in English when the
 * interface is English; everything else (own threats, catalog texts) as
 * stored. Stored values stay German. */
export function gefTitel(
  kennung: string,
  titel: string,
  sprache: string,
): string {
  if (sprache.startsWith("en") && ELEMENTARE_EN[kennung])
    return ELEMENTARE_EN[kennung];
  return titel;
}
