package limits

// ProjectAgents limits a project's agents.
const ProjectAgents Key = "project.agents"

func appCatalogue() []Def {
	return []Def{
		{Key: ProjectAgents, Kind: Count, Subject: SubjectProject, Cloud: 5, SelfHosted: Unlimited},
	}
}

func appSentence(key Key, n string) (string, bool) {
	if key == ProjectAgents {
		return "This project has reached its limit of " + n + plural(n == "1", " agent", " agents") + ".", true
	}
	return "", false
}
