# Projets

Un projet est un ensemble de dépôts sur lesquels travaillent des sessions. Il a
un identifiant stable, `prj_…`, attribué à sa création, et un nom. Le nom sert
aux commandes et peut changer ; l'identifiant reste, et chaque session le porte à
côté du nom de son projet.

Un projet sans membre est un projet ouvert : seule la personne locale peut le
gérer, et il reste visible. Dès qu'un membre est ajouté, le projet devient
gouverné : chaque action passe par les rôles ci-dessous.

## Rôles

| Rôle | Ce qu'il permet sur le projet |
|------|-------------------------------|
| `admin` | Gère les membres, les hôtes et la visibilité, et ajoute ou retire les dépôts. Le dernier admin ne peut pas être retiré ni se retirer. |
| `ecrire` | Lance des sessions dans le projet et écrit dans sa mémoire. |
| `lire` | Voit le projet, sans rien lancer. |

Un membre peut être une personne ou une organisation. Une session lancée dans
un projet gouverné exige le rôle `ecrire` ou `admin` ; un membre `lire` est
refusé avant toute place réservée. Les verbes de projet sont refusés aux
sessions : seule une personne peut les exécuter.

## Visibilité

| Visibilité | Qui voit le projet au-delà de ses membres |
|------------|-------------------------------------------|
| `private` | Personne, seuls les admins le voient. |
| `project` | Tous les membres du projet. |
| `org` | Les membres des organisations qui le détiennent, et les membres directs. |
| `public` | Quiconque le demande. |

Un projet privé n'apparaît ni dans `project list` ni dans `project show` pour
celui qui n'est pas admin.

## Hôtes

Un projet peut déclarer les hôtes sur lesquels il tourne. Une session qui ne
demande aucun hôte prend le premier hôte déclaré. Une session qui demande un hôte
absent de cette liste est refusée avant toute création de worktree. Un projet
sans hôte déclaré accepte n'importe quel hôte, comme avant.

## Commandes

| Commande | Ce qu'elle fait | Qui peut l'exécuter |
|----------|-----------------|---------------------|
| `project add <projet> --member <membre> --role <rôle>` | Ajoute un membre avec son rôle. | Admin du projet, ou la personne locale si le projet est ouvert |
| `project remove <projet> --member <membre>` | Retire un membre. | Admin du projet |
| `project role <projet> --member <membre> --role <rôle>` | Change le rôle d'un membre. | Admin du projet |
| `project host-add <projet> --host <hôte>` | Déclare un hôte sur lequel le projet tourne. | Admin du projet |
| `project visibility <projet> --visibility <visibilité>` | Fixe la visibilité du projet. | Admin du projet |
| `project repo-add`, `project repo-remove` | Ajoutent ou retirent un dépôt. | Même règle que `project add` |

Chaque changement est journalisé avec la personne qui l'a fait.

## Limites actuelles

- La visibilité se règle pour le projet entier. Il n'existe pas encore de
  visibilité par élément.
- Un membre ne rejoint un projet que par un ajout direct par un admin. Le lien
  d'invitation n'est pas implémenté.
- Une session déplacée ou reprise n'est pas encore soumise au rôle `ecrire`.
- Les sessions s'appuient toujours sur le nom du projet pour la plupart des
  lectures. L'identifiant `prj_…` est enregistré et migré, mais il n'est pas
  encore la clé de recherche.
