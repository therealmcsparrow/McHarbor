// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Codes of workload identity: trust policy administration and the CI token exchange.
const (
	ErrWorkloadNameCode            i18n.MsgCode = "err.api_key.workload.name_required"
	ErrWorkloadNameTakenCode       i18n.MsgCode = "err.api_key.workload.name_taken"
	ErrWorkloadIssuerCode          i18n.MsgCode = "err.api_key.workload.issuer_invalid"
	ErrWorkloadPresetCode          i18n.MsgCode = "err.api_key.workload.preset_invalid"
	ErrWorkloadAudienceCode        i18n.MsgCode = "err.api_key.workload.audience_invalid"
	ErrWorkloadRulesCode           i18n.MsgCode = "err.api_key.workload.rules_invalid"
	ErrWorkloadRulesUnboundCode    i18n.MsgCode = "err.api_key.workload.rules_unbound"
	ErrWorkloadRolesCode           i18n.MsgCode = "err.api_key.workload.roles_required"
	ErrWorkloadScopeCode           i18n.MsgCode = "err.api_key.workload.scope_outside_roles"
	ErrWorkloadTTLInvalidCode      i18n.MsgCode = "err.api_key.workload.ttl_invalid"
	ErrWorkloadNotFoundCode        i18n.MsgCode = "err.api_key.workload.policy_not_found"
	ErrWorkloadListFailedCode      i18n.MsgCode = "err.api_key.workload.list_failed"
	ErrWorkloadSaveFailedCode      i18n.MsgCode = "err.api_key.workload.save_failed"
	ErrWorkloadDeleteFailedCode    i18n.MsgCode = "err.api_key.workload.delete_failed"
	MsgWorkloadPolicyDeletedCode   i18n.MsgCode = "msg.api_key.workload.policy_deleted"
	ErrWorkloadTokenInvalidCode    i18n.MsgCode = "err.api_key.workload.token_invalid" //nolint:gosec // G101: a message code, not a credential
	ErrWorkloadTokenExpiredCode    i18n.MsgCode = "err.api_key.workload.token_expired" //nolint:gosec // G101: a message code, not a credential
	ErrWorkloadNoPolicyCode        i18n.MsgCode = "err.api_key.workload.no_policy"
	ErrWorkloadAmbiguousCode       i18n.MsgCode = "err.api_key.workload.ambiguous"
	ErrWorkloadReplayCode          i18n.MsgCode = "err.api_key.workload.replay"
	ErrWorkloadTTLCode             i18n.MsgCode = "err.api_key.workload.ttl_exceeds_policy"
	ErrWorkloadTooManyCode         i18n.MsgCode = "err.api_key.workload.too_many"
	ErrWorkloadKeysUnavailableCode i18n.MsgCode = "err.api_key.workload.keys_unavailable"
	ErrWorkloadExchangeFailedCode  i18n.MsgCode = "err.api_key.workload.exchange_failed"
	ErrAPIKeyPrincipalKeysRetired  i18n.MsgCode = "err.api_key.principal_keys_retired" //nolint:gosec // G101: a message code, not a credential
	ErrOnBehalfSessionCode         i18n.MsgCode = "err.api_key.on_behalf.session_required"
	ErrOnBehalfGrantCode           i18n.MsgCode = "err.api_key.on_behalf.grant_not_allowed"
	ErrOnBehalfWorkloadCode        i18n.MsgCode = "err.api_key.on_behalf.workload_principal"
	ErrOnBehalfSaveFailedCode      i18n.MsgCode = "err.api_key.on_behalf.save_failed"
	ErrAPIKeyPrincipalImmutable    i18n.MsgCode = "err.api_key.principal_key_immutable" //nolint:gosec // G101: a message code, not a credential
	ErrWorkloadMaxAgeCode          i18n.MsgCode = "err.api_key.workload.max_token_age_invalid"
	ErrWorkloadNeedsSessionCode    i18n.MsgCode = "err.api_key.workload.session_required"
)

// workloadMessages holds the six translations of the codes above.
var workloadMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeyPrincipalKeysRetired:  "Keys for a service principal can be created only once it is allowed on-behalf approval keys; other service principals authenticate only through keys a workload identity trust policy mints",
		ErrOnBehalfSessionCode:         "On-behalf approval keys can only be allowed or created from a signed-in session, not with an API key",
		ErrOnBehalfGrantCode:           "An on-behalf approval key carries only approvals.view and approvals.decide, and no role",
		ErrOnBehalfWorkloadCode:        "A workload identity principal cannot be allowed on-behalf approval keys",
		ErrOnBehalfSaveFailedCode:      "Failed to change on-behalf approval keys",
		ErrAPIKeyPrincipalImmutable:    "A service principal's API key cannot be edited or rotated; create a new one on the principal's page and revoke this one",
		ErrWorkloadMaxAgeCode:          "The maximum token age must be 1 to 360 minutes",
		ErrWorkloadNeedsSessionCode:    "Trust policies can only be changed from a signed-in session, not with an API key",
		ErrWorkloadNameCode:            "A trust policy needs a name of at most 100 characters",
		ErrWorkloadNameTakenCode:       "A trust policy with this name already exists",
		ErrWorkloadIssuerCode:          "The issuer must be an https URL without a query string",
		ErrWorkloadPresetCode:          "Unknown issuer preset",
		ErrWorkloadAudienceCode:        "The audience must be 1 to 200 characters without spaces",
		ErrWorkloadRulesCode:           "Each claim rule needs a claim name and a pattern, and a policy holds 1 to 16 rules",
		ErrWorkloadRulesUnboundCode:    "Add a claim rule that pins the repository or project owner, such as repository = acme/*",
		ErrWorkloadRolesCode:           "A trust policy must grant at least one role",
		ErrWorkloadScopeCode:           "Every scope must be carried by one of the policy's roles",
		ErrWorkloadTTLInvalidCode:      "The key lifetime must be 1 to 60 minutes",
		ErrWorkloadNotFoundCode:        "Trust policy not found",
		ErrWorkloadListFailedCode:      "Failed to list trust policies",
		ErrWorkloadSaveFailedCode:      "Failed to save the trust policy",
		ErrWorkloadDeleteFailedCode:    "Failed to delete the trust policy",
		MsgWorkloadPolicyDeletedCode:   "Trust policy deleted",
		ErrWorkloadTokenInvalidCode:    "The CI token is not valid for this server",
		ErrWorkloadTokenExpiredCode:    "The CI token has expired, is not valid yet, or was issued too long ago",
		ErrWorkloadNoPolicyCode:        "No enabled trust policy accepts this CI token",
		ErrWorkloadAmbiguousCode:       "More than one trust policy accepts this CI token; name one with policy",
		ErrWorkloadReplayCode:          "This CI token has already been exchanged",
		ErrWorkloadTTLCode:             "The requested lifetime is longer than the trust policy allows",
		ErrWorkloadTooManyCode:         "This trust policy already has 100 live keys; wait for one to expire",
		ErrWorkloadKeysUnavailableCode: "The CI provider's signing keys could not be fetched; try again shortly",
		ErrWorkloadExchangeFailedCode:  "Failed to exchange the CI token",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeyPrincipalKeysRetired:  "Sleutels voor een serviceprincipal kunnen pas worden aangemaakt als die sleutels voor goedkeuring namens anderen mag hebben; andere serviceprincipals melden zich alleen aan met sleutels die een vertrouwensbeleid voor workload-identiteit uitgeeft",
		ErrOnBehalfSessionCode:         "Sleutels voor goedkeuring namens anderen kunnen alleen vanuit een aangemelde sessie worden toegestaan of aangemaakt, niet met een API-sleutel",
		ErrOnBehalfGrantCode:           "Een sleutel voor goedkeuring namens anderen heeft alleen approvals.view en approvals.decide, en geen rol",
		ErrOnBehalfWorkloadCode:        "Een workload-identiteitsprincipal kan geen sleutels voor goedkeuring namens anderen krijgen",
		ErrOnBehalfSaveFailedCode:      "Kan sleutels voor goedkeuring namens anderen niet wijzigen",
		ErrAPIKeyPrincipalImmutable:    "Een API-sleutel van een service-principal kan niet worden bewerkt of geroteerd; maak een nieuwe aan op de pagina van de principal en trek deze in",
		ErrWorkloadMaxAgeCode:          "De maximale tokenleeftijd moet 1 tot 360 minuten zijn",
		ErrWorkloadNeedsSessionCode:    "Vertrouwensbeleid kan alleen vanuit een aangemelde sessie worden gewijzigd, niet met een API-sleutel",
		ErrWorkloadNameCode:            "Een vertrouwensbeleid heeft een naam van maximaal 100 tekens nodig",
		ErrWorkloadNameTakenCode:       "Er bestaat al een vertrouwensbeleid met deze naam",
		ErrWorkloadIssuerCode:          "De uitgever moet een https-URL zonder querystring zijn",
		ErrWorkloadPresetCode:          "Onbekende uitgever-voorinstelling",
		ErrWorkloadAudienceCode:        "De audience moet 1 tot 200 tekens zonder spaties zijn",
		ErrWorkloadRulesCode:           "Elke claimregel heeft een claimnaam en een patroon nodig, en een beleid bevat 1 tot 16 regels",
		ErrWorkloadRulesUnboundCode:    "Voeg een claimregel toe die de eigenaar van de repository of het project vastlegt, zoals repository = acme/*",
		ErrWorkloadRolesCode:           "Een vertrouwensbeleid moet minstens één rol toekennen",
		ErrWorkloadScopeCode:           "Elke scope moet door een van de rollen van het beleid worden gedragen",
		ErrWorkloadTTLInvalidCode:      "De levensduur van de sleutel moet 1 tot 60 minuten zijn",
		ErrWorkloadNotFoundCode:        "Vertrouwensbeleid niet gevonden",
		ErrWorkloadListFailedCode:      "Kan vertrouwensbeleid niet ophalen",
		ErrWorkloadSaveFailedCode:      "Kan het vertrouwensbeleid niet opslaan",
		ErrWorkloadDeleteFailedCode:    "Kan het vertrouwensbeleid niet verwijderen",
		MsgWorkloadPolicyDeletedCode:   "Vertrouwensbeleid verwijderd",
		ErrWorkloadTokenInvalidCode:    "Het CI-token is niet geldig voor deze server",
		ErrWorkloadTokenExpiredCode:    "Het CI-token is verlopen, nog niet geldig, of te lang geleden uitgegeven",
		ErrWorkloadNoPolicyCode:        "Geen ingeschakeld vertrouwensbeleid accepteert dit CI-token",
		ErrWorkloadAmbiguousCode:       "Meer dan één vertrouwensbeleid accepteert dit CI-token; noem er één met policy",
		ErrWorkloadReplayCode:          "Dit CI-token is al ingewisseld",
		ErrWorkloadTTLCode:             "De gevraagde levensduur is langer dan het vertrouwensbeleid toestaat",
		ErrWorkloadTooManyCode:         "Dit vertrouwensbeleid heeft al 100 actieve sleutels; wacht tot er een verloopt",
		ErrWorkloadKeysUnavailableCode: "De ondertekeningssleutels van de CI-aanbieder konden niet worden opgehaald; probeer het zo opnieuw",
		ErrWorkloadExchangeFailedCode:  "Kan het CI-token niet inwisselen",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeyPrincipalKeysRetired:  "Schlüssel für ein Dienstkonto können erst erstellt werden, wenn es Schlüssel für Genehmigungen im Namen anderer haben darf; andere Dienstkonten authentifizieren sich nur mit Schlüsseln, die eine Vertrauensrichtlinie für Workload-Identität ausstellt",
		ErrOnBehalfSessionCode:         "Schlüssel für Genehmigungen im Namen anderer können nur aus einer angemeldeten Sitzung erlaubt oder erstellt werden, nicht mit einem API-Schlüssel",
		ErrOnBehalfGrantCode:           "Ein Schlüssel für Genehmigungen im Namen anderer trägt nur approvals.view und approvals.decide und keine Rolle",
		ErrOnBehalfWorkloadCode:        "Ein Workload-Identitäts-Principal kann keine Schlüssel für Genehmigungen im Namen anderer erhalten",
		ErrOnBehalfSaveFailedCode:      "Schlüssel für Genehmigungen im Namen anderer konnten nicht geändert werden",
		ErrAPIKeyPrincipalImmutable:    "Ein API-Schlüssel eines Service-Principals kann nicht bearbeitet oder rotiert werden; erstellen Sie auf der Seite des Principals einen neuen und widerrufen Sie diesen",
		ErrWorkloadMaxAgeCode:          "Das maximale Token-Alter muss 1 bis 360 Minuten betragen",
		ErrWorkloadNeedsSessionCode:    "Vertrauensrichtlinien können nur aus einer angemeldeten Sitzung geändert werden, nicht mit einem API-Schlüssel",
		ErrWorkloadNameCode:            "Eine Vertrauensrichtlinie braucht einen Namen mit höchstens 100 Zeichen",
		ErrWorkloadNameTakenCode:       "Eine Vertrauensrichtlinie mit diesem Namen existiert bereits",
		ErrWorkloadIssuerCode:          "Der Aussteller muss eine https-URL ohne Abfragezeichenfolge sein",
		ErrWorkloadPresetCode:          "Unbekannte Aussteller-Vorlage",
		ErrWorkloadAudienceCode:        "Die Audience muss 1 bis 200 Zeichen ohne Leerzeichen lang sein",
		ErrWorkloadRulesCode:           "Jede Claim-Regel braucht einen Claim-Namen und ein Muster, und eine Richtlinie enthält 1 bis 16 Regeln",
		ErrWorkloadRulesUnboundCode:    "Fügen Sie eine Claim-Regel hinzu, die den Eigentümer des Repositorys oder Projekts festlegt, etwa repository = acme/*",
		ErrWorkloadRolesCode:           "Eine Vertrauensrichtlinie muss mindestens eine Rolle vergeben",
		ErrWorkloadScopeCode:           "Jeder Scope muss von einer der Rollen der Richtlinie abgedeckt sein",
		ErrWorkloadTTLInvalidCode:      "Die Schlüssellebensdauer muss 1 bis 60 Minuten betragen",
		ErrWorkloadNotFoundCode:        "Vertrauensrichtlinie nicht gefunden",
		ErrWorkloadListFailedCode:      "Vertrauensrichtlinien konnten nicht aufgelistet werden",
		ErrWorkloadSaveFailedCode:      "Die Vertrauensrichtlinie konnte nicht gespeichert werden",
		ErrWorkloadDeleteFailedCode:    "Die Vertrauensrichtlinie konnte nicht gelöscht werden",
		MsgWorkloadPolicyDeletedCode:   "Vertrauensrichtlinie gelöscht",
		ErrWorkloadTokenInvalidCode:    "Das CI-Token ist für diesen Server nicht gültig",
		ErrWorkloadTokenExpiredCode:    "Das CI-Token ist abgelaufen, noch nicht gültig oder zu lange her ausgestellt",
		ErrWorkloadNoPolicyCode:        "Keine aktivierte Vertrauensrichtlinie akzeptiert dieses CI-Token",
		ErrWorkloadAmbiguousCode:       "Mehr als eine Vertrauensrichtlinie akzeptiert dieses CI-Token; benennen Sie eine mit policy",
		ErrWorkloadReplayCode:          "Dieses CI-Token wurde bereits ausgetauscht",
		ErrWorkloadTTLCode:             "Die angeforderte Lebensdauer ist länger, als die Vertrauensrichtlinie erlaubt",
		ErrWorkloadTooManyCode:         "Diese Vertrauensrichtlinie hat bereits 100 aktive Schlüssel; warten Sie, bis einer abläuft",
		ErrWorkloadKeysUnavailableCode: "Die Signaturschlüssel des CI-Anbieters konnten nicht abgerufen werden; versuchen Sie es gleich erneut",
		ErrWorkloadExchangeFailedCode:  "Das CI-Token konnte nicht ausgetauscht werden",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeyPrincipalKeysRetired:  "Solo se pueden crear claves para una cuenta de servicio cuando se le permiten claves de aprobación en nombre de otros; las demás cuentas de servicio solo se autentican con claves que emite una política de confianza de identidad de carga de trabajo",
		ErrOnBehalfSessionCode:         "Las claves de aprobación en nombre de otros solo se pueden permitir o crear desde una sesión iniciada, no con una clave API",
		ErrOnBehalfGrantCode:           "Una clave de aprobación en nombre de otros solo lleva approvals.view y approvals.decide, y ningún rol",
		ErrOnBehalfWorkloadCode:        "Una entidad de identidad de carga de trabajo no puede recibir claves de aprobación en nombre de otros",
		ErrOnBehalfSaveFailedCode:      "No se pudieron cambiar las claves de aprobación en nombre de otros",
		ErrAPIKeyPrincipalImmutable:    "La clave API de una entidad de servicio no se puede editar ni rotar; cree una nueva en la página de la entidad y revoque esta",
		ErrWorkloadMaxAgeCode:          "La antigüedad máxima del token debe ser de 1 a 360 minutos",
		ErrWorkloadNeedsSessionCode:    "Las políticas de confianza solo se pueden cambiar desde una sesión iniciada, no con una clave API",
		ErrWorkloadNameCode:            "Una política de confianza necesita un nombre de 100 caracteres como máximo",
		ErrWorkloadNameTakenCode:       "Ya existe una política de confianza con este nombre",
		ErrWorkloadIssuerCode:          "El emisor debe ser una URL https sin cadena de consulta",
		ErrWorkloadPresetCode:          "Preajuste de emisor desconocido",
		ErrWorkloadAudienceCode:        "La audiencia debe tener de 1 a 200 caracteres sin espacios",
		ErrWorkloadRulesCode:           "Cada regla de claim necesita un nombre de claim y un patrón, y una política tiene de 1 a 16 reglas",
		ErrWorkloadRulesUnboundCode:    "Añada una regla de claim que fije el propietario del repositorio o proyecto, como repository = acme/*",
		ErrWorkloadRolesCode:           "Una política de confianza debe conceder al menos un rol",
		ErrWorkloadScopeCode:           "Cada ámbito debe estar incluido en uno de los roles de la política",
		ErrWorkloadTTLInvalidCode:      "La vigencia de la clave debe ser de 1 a 60 minutos",
		ErrWorkloadNotFoundCode:        "Política de confianza no encontrada",
		ErrWorkloadListFailedCode:      "No se pudieron listar las políticas de confianza",
		ErrWorkloadSaveFailedCode:      "No se pudo guardar la política de confianza",
		ErrWorkloadDeleteFailedCode:    "No se pudo eliminar la política de confianza",
		MsgWorkloadPolicyDeletedCode:   "Política de confianza eliminada",
		ErrWorkloadTokenInvalidCode:    "El token de CI no es válido para este servidor",
		ErrWorkloadTokenExpiredCode:    "El token de CI ha caducado, aún no es válido o se emitió hace demasiado tiempo",
		ErrWorkloadNoPolicyCode:        "Ninguna política de confianza habilitada acepta este token de CI",
		ErrWorkloadAmbiguousCode:       "Más de una política de confianza acepta este token de CI; indique una con policy",
		ErrWorkloadReplayCode:          "Este token de CI ya se ha intercambiado",
		ErrWorkloadTTLCode:             "La vigencia solicitada supera la que permite la política de confianza",
		ErrWorkloadTooManyCode:         "Esta política de confianza ya tiene 100 claves activas; espere a que caduque una",
		ErrWorkloadKeysUnavailableCode: "No se pudieron obtener las claves de firma del proveedor de CI; inténtelo de nuevo en breve",
		ErrWorkloadExchangeFailedCode:  "No se pudo intercambiar el token de CI",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeyPrincipalKeysRetired:  "Des clés ne peuvent être créées pour un compte de service qu'une fois qu'il est autorisé à détenir des clés d'approbation pour le compte d'autrui ; les autres comptes de service ne s'authentifient qu'avec les clés qu'émet une politique de confiance d'identité de charge de travail",
		ErrOnBehalfSessionCode:         "Les clés d'approbation pour le compte d'autrui ne peuvent être autorisées ou créées que depuis une session connectée, pas avec une clé API",
		ErrOnBehalfGrantCode:           "Une clé d'approbation pour le compte d'autrui ne porte que approvals.view et approvals.decide, et aucun rôle",
		ErrOnBehalfWorkloadCode:        "Une identité de charge de travail ne peut pas recevoir de clés d'approbation pour le compte d'autrui",
		ErrOnBehalfSaveFailedCode:      "Impossible de modifier les clés d'approbation pour le compte d'autrui",
		ErrAPIKeyPrincipalImmutable:    "La clé API d'un principal de service ne peut être ni modifiée ni renouvelée ; créez-en une nouvelle sur la page du principal et révoquez celle-ci",
		ErrWorkloadMaxAgeCode:          "L'âge maximal du jeton doit être de 1 à 360 minutes",
		ErrWorkloadNeedsSessionCode:    "Les politiques de confiance ne peuvent être modifiées que depuis une session connectée, pas avec une clé API",
		ErrWorkloadNameCode:            "Une politique de confiance a besoin d'un nom de 100 caractères au plus",
		ErrWorkloadNameTakenCode:       "Une politique de confiance portant ce nom existe déjà",
		ErrWorkloadIssuerCode:          "L'émetteur doit être une URL https sans chaîne de requête",
		ErrWorkloadPresetCode:          "Préréglage d'émetteur inconnu",
		ErrWorkloadAudienceCode:        "L'audience doit compter de 1 à 200 caractères sans espace",
		ErrWorkloadRulesCode:           "Chaque règle de claim a besoin d'un nom de claim et d'un motif, et une politique contient de 1 à 16 règles",
		ErrWorkloadRulesUnboundCode:    "Ajoutez une règle de claim qui fixe le propriétaire du dépôt ou du projet, par exemple repository = acme/*",
		ErrWorkloadRolesCode:           "Une politique de confiance doit accorder au moins un rôle",
		ErrWorkloadScopeCode:           "Chaque portée doit être couverte par l'un des rôles de la politique",
		ErrWorkloadTTLInvalidCode:      "La durée de vie de la clé doit être de 1 à 60 minutes",
		ErrWorkloadNotFoundCode:        "Politique de confiance introuvable",
		ErrWorkloadListFailedCode:      "Impossible de lister les politiques de confiance",
		ErrWorkloadSaveFailedCode:      "Impossible d'enregistrer la politique de confiance",
		ErrWorkloadDeleteFailedCode:    "Impossible de supprimer la politique de confiance",
		MsgWorkloadPolicyDeletedCode:   "Politique de confiance supprimée",
		ErrWorkloadTokenInvalidCode:    "Le jeton CI n'est pas valide pour ce serveur",
		ErrWorkloadTokenExpiredCode:    "Le jeton CI a expiré, n'est pas encore valide ou a été émis il y a trop longtemps",
		ErrWorkloadNoPolicyCode:        "Aucune politique de confiance activée n'accepte ce jeton CI",
		ErrWorkloadAmbiguousCode:       "Plusieurs politiques de confiance acceptent ce jeton CI ; désignez-en une avec policy",
		ErrWorkloadReplayCode:          "Ce jeton CI a déjà été échangé",
		ErrWorkloadTTLCode:             "La durée de vie demandée dépasse celle que permet la politique de confiance",
		ErrWorkloadTooManyCode:         "Cette politique de confiance a déjà 100 clés actives ; attendez qu'une expire",
		ErrWorkloadKeysUnavailableCode: "Les clés de signature du fournisseur CI n'ont pas pu être récupérées ; réessayez sous peu",
		ErrWorkloadExchangeFailedCode:  "Impossible d'échanger le jeton CI",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAPIKeyPrincipalKeysRetired:  "Só é possível criar chaves para uma conta de serviço depois de lhe serem permitidas chaves de aprovação em nome de outros; as restantes contas de serviço só se autenticam com chaves emitidas por uma política de confiança de identidade de carga de trabalho",
		ErrOnBehalfSessionCode:         "As chaves de aprovação em nome de outros só podem ser permitidas ou criadas a partir de uma sessão iniciada, não com uma chave API",
		ErrOnBehalfGrantCode:           "Uma chave de aprovação em nome de outros só tem approvals.view e approvals.decide, e nenhuma função",
		ErrOnBehalfWorkloadCode:        "Uma identidade de carga de trabalho não pode receber chaves de aprovação em nome de outros",
		ErrOnBehalfSaveFailedCode:      "Não foi possível alterar as chaves de aprovação em nome de outros",
		ErrAPIKeyPrincipalImmutable:    "A chave API de uma entidade de serviço não pode ser editada nem rodada; crie uma nova na página da entidade e revogue esta",
		ErrWorkloadMaxAgeCode:          "A idade máxima do token tem de ser de 1 a 360 minutos",
		ErrWorkloadNeedsSessionCode:    "As políticas de confiança só podem ser alteradas a partir de uma sessão iniciada, não com uma chave API",
		ErrWorkloadNameCode:            "Uma política de confiança precisa de um nome com no máximo 100 caracteres",
		ErrWorkloadNameTakenCode:       "Já existe uma política de confiança com este nome",
		ErrWorkloadIssuerCode:          "O emissor tem de ser um URL https sem cadeia de consulta",
		ErrWorkloadPresetCode:          "Predefinição de emissor desconhecida",
		ErrWorkloadAudienceCode:        "A audiência tem de ter de 1 a 200 caracteres sem espaços",
		ErrWorkloadRulesCode:           "Cada regra de claim precisa de um nome de claim e de um padrão, e uma política tem de 1 a 16 regras",
		ErrWorkloadRulesUnboundCode:    "Adicione uma regra de claim que fixe o proprietário do repositório ou projeto, como repository = acme/*",
		ErrWorkloadRolesCode:           "Uma política de confiança tem de conceder pelo menos uma função",
		ErrWorkloadScopeCode:           "Cada âmbito tem de estar incluído numa das funções da política",
		ErrWorkloadTTLInvalidCode:      "A duração da chave tem de ser de 1 a 60 minutos",
		ErrWorkloadNotFoundCode:        "Política de confiança não encontrada",
		ErrWorkloadListFailedCode:      "Não foi possível listar as políticas de confiança",
		ErrWorkloadSaveFailedCode:      "Não foi possível guardar a política de confiança",
		ErrWorkloadDeleteFailedCode:    "Não foi possível eliminar a política de confiança",
		MsgWorkloadPolicyDeletedCode:   "Política de confiança eliminada",
		ErrWorkloadTokenInvalidCode:    "O token de CI não é válido para este servidor",
		ErrWorkloadTokenExpiredCode:    "O token de CI expirou, ainda não é válido ou foi emitido há demasiado tempo",
		ErrWorkloadNoPolicyCode:        "Nenhuma política de confiança ativa aceita este token de CI",
		ErrWorkloadAmbiguousCode:       "Mais de uma política de confiança aceita este token de CI; indique uma com policy",
		ErrWorkloadReplayCode:          "Este token de CI já foi trocado",
		ErrWorkloadTTLCode:             "A duração pedida é maior do que a política de confiança permite",
		ErrWorkloadTooManyCode:         "Esta política de confiança já tem 100 chaves ativas; aguarde que uma expire",
		ErrWorkloadKeysUnavailableCode: "Não foi possível obter as chaves de assinatura do fornecedor de CI; tente novamente dentro de momentos",
		ErrWorkloadExchangeFailedCode:  "Não foi possível trocar o token de CI",
	},
}
