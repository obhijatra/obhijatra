plugins {
    `kotlin-dsl`
}

gradlePlugin {
    plugins {
        register("gates") {
            id = "obhijatra.gates"
            implementationClass = "io.github.obhijatra.buildlogic.GatesPlugin"
        }
    }
}

dependencies {
    testImplementation(libs.junit)
}

tasks.test {
    useJUnit()
}
