package skills

// MaxSkillFiles is the most files one version of a skill may hold.
const MaxSkillFiles = 256

// MaxSkillFileBytes is the size in bytes beyond which one file of a skill is refused.
const MaxSkillFileBytes = 1 << 20

// MaxSkillBytes is the total size in bytes of one version of a skill.
const MaxSkillBytes = 4 << 20
